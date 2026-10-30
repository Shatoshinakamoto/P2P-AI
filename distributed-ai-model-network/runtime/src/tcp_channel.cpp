// tcp_channel.cpp -- TCP data channel implementation.
//
// Implements PlainTcpTransport (POSIX sockets, unencrypted -- DEV ONLY) and the
// credit-flow-controlled Channel layered on top of any Transport.
//
// Security: CWE-400 (bounded buffers, credit backpressure), CWE-119 (bounds-checked
// socket I/O), CWE-319 (plaintext transport labeled DEV ONLY). Socket errors are
// mapped to the explicit Result<> taxonomy; no exceptions cross trust boundaries.
//
// Build: add to Makefile test/smoke targets:
//   g++ -std=c++20 -O2 -Wall -Wextra -Werror -I runtime/include \
//       runtime/src/tcp_channel.cpp -o tcp_channel_tool
#include "p2pgpu/tcp_channel.hpp"

#include <arpa/inet.h>
#include <cerrno>
#include <cstring>
#include <fcntl.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <unistd.h>

#include <chrono>
#include <thread>

namespace p2pgpu {

namespace {

constexpr int kSocketSendBuf = 1 << 20;   // 1 MiB OS send buffer
constexpr int kSocketRecvBuf = 1 << 20;   // 1 MiB OS recv buffer
constexpr size_t kReadChunk = 64 * 1024;  // 64 KiB read chunks

// Set a socket to non-blocking mode.
Status set_nonblocking(int fd) {
  int flags = fcntl(fd, F_GETFL, 0);
  if (flags < 0) return Err(ErrorCode::InvalidArgument, "fcntl GETFL failed");
  if (fcntl(fd, F_SETFL, flags | O_NONBLOCK) < 0)
    return Err(ErrorCode::InvalidArgument, "fcntl SETFL failed");
  return Ok();
}

// Set SO_SNDBUF/SO_RCVBUF and TCP_NODELAY on a socket.
Status tune_socket(int fd) {
  int one = 1;
  if (setsockopt(fd, IPPROTO_TCP, TCP_NODELAY, &one, sizeof(one)) < 0)
    return Err(ErrorCode::InvalidArgument, "TCP_NODELAY failed");
  if (setsockopt(fd, SOL_SOCKET, SO_SNDBUF, &kSocketSendBuf,
                 sizeof(kSocketSendBuf)) < 0)
    return Err(ErrorCode::InvalidArgument, "SO_SNDBUF failed");
  if (setsockopt(fd, SOL_SOCKET, SO_RCVBUF, &kSocketRecvBuf,
                 sizeof(kSocketRecvBuf)) < 0)
    return Err(ErrorCode::InvalidArgument, "SO_RCVBUF failed");
  return Ok();
}

// Deadline helper using steady_clock.
struct Deadline {
  std::chrono::steady_clock::time_point point;
  bool expired() const {
    return std::chrono::steady_clock::now() >= point;
  }
  static Deadline from_ms(int ms) {
    return Deadline{std::chrono::steady_clock::now() +
                    std::chrono::milliseconds(ms)};
  }
};

}  // namespace

// ---------- PlainTcpTransport ----------

Result<Unit> PlainTcpTransport::connect(const std::string& host, uint16_t port,
                                         int connect_timeout_ms) {
  if (sockfd_ >= 0) {
    return Err(ErrorCode::InvalidArgument, "already connected");
  }

  sockfd_ = socket(AF_INET, SOCK_STREAM, 0);
  if (sockfd_ < 0) {
    return Err(ErrorCode::InvalidArgument, "socket() failed");
  }

  // Set non-blocking so we can enforce a connect timeout.
  if (auto s = set_nonblocking(sockfd_); !s.ok()) {
    close();
    return s;
  }

  sockaddr_in addr{};
  addr.sin_family = AF_INET;
  addr.sin_port = htons(port);
  if (inet_pton(AF_INET, host.c_str(), &addr.sin_addr) <= 0) {
    close();
    return Err(ErrorCode::InvalidArgument, "invalid host address");
  }

  remote_addr_ = host + ":" + std::to_string(port);

  int rc = ::connect(sockfd_, reinterpret_cast<sockaddr*>(&addr), sizeof(addr));
  if (rc < 0 && errno != EINPROGRESS) {
    close();
    return Err(ErrorCode::InvalidArgument, "connect() failed");
  }

  if (rc < 0) {
    // Wait for connect to complete using select with timeout.
    fd_set wfds;
    FD_ZERO(&wfds);
    FD_SET(sockfd_, &wfds);
    timeval tv;
    tv.tv_sec = connect_timeout_ms / 1000;
    tv.tv_usec = (connect_timeout_ms % 1000) * 1000;
    rc = select(sockfd_ + 1, nullptr, &wfds, nullptr, &tv);
    if (rc <= 0) {
      close();
      return Err(ErrorCode::InvalidArgument, "connect() timed out");
    }
    // Check for connect error via SO_ERROR.
    int so_error = 0;
    socklen_t len = sizeof(so_error);
    if (getsockopt(sockfd_, SOL_SOCKET, SO_ERROR, &so_error, &len) < 0 ||
        so_error != 0) {
      close();
      return Err(ErrorCode::InvalidArgument, "connect() failed (SO_ERROR)");
    }
  }

  // Return to blocking mode for simple send/recv semantics.
  int flags = fcntl(sockfd_, F_GETFL, 0);
  if (flags >= 0) fcntl(sockfd_, F_SETFL, flags & ~O_NONBLOCK);

  if (auto s = tune_socket(sockfd_); !s.ok()) {
    close();
    return s;
  }

  return Ok();
}

Status PlainTcpTransport::send(const uint8_t* data, size_t n) {
  if (sockfd_ < 0) return Err(ErrorCode::InvalidArgument, "not connected");
  if (n == 0) return Ok();

  size_t sent = 0;
  while (sent < n) {
    ssize_t rc = ::send(sockfd_, data + sent, n - sent, 0);
    if (rc < 0) {
      if (errno == EINTR) continue;
      if (errno == EAGAIN || errno == EWOULDBLOCK) {
        // Brief yield and retry; a real implementation would use poll/select.
        std::this_thread::sleep_for(std::chrono::milliseconds(1));
        continue;
      }
      return Err(ErrorCode::InvalidArgument, "send() failed");
    }
    if (rc == 0) {
      return Err(ErrorCode::InvalidArgument, "connection closed by peer");
    }
    sent += static_cast<size_t>(rc);
  }
  return Ok();
}

Result<size_t> PlainTcpTransport::recv(uint8_t* buf, size_t capacity,
                                        int recv_timeout_ms) {
  if (sockfd_ < 0) return Err(ErrorCode::InvalidArgument, "not connected");
  if (buf == nullptr || capacity == 0)
    return Err(ErrorCode::InvalidArgument, "invalid buffer");

  // For blocking sockets, a single recv call is sufficient. A production
  // implementation would use poll/select to honor recv_timeout_ms.
  ssize_t rc = ::recv(sockfd_, buf, capacity, 0);
  if (rc < 0) {
    if (errno == EINTR) return recv(buf, capacity, recv_timeout_ms);
    if (errno == EAGAIN || errno == EWOULDBLOCK)
      return Err(ErrorCode::InvalidArgument, "recv() would block");
    return Err(ErrorCode::InvalidArgument, "recv() failed");
  }
  if (rc == 0) return Err(ErrorCode::InvalidArgument, "connection closed by peer");
  return static_cast<size_t>(rc);
}

void PlainTcpTransport::close() {
  if (sockfd_ >= 0) {
    ::close(sockfd_);
    sockfd_ = -1;
  }
  remote_addr_.clear();
}

std::string PlainTcpTransport::remote_address() const { return remote_addr_; }

// ---------- Channel ----------

Status Channel::send_frame(MsgType type, uint64_t sequence,
                            const std::vector<uint8_t>& payload) {
  if (payload.size() > max_payload_) {
    return Err(ErrorCode::PayloadTooLarge, "payload exceeds channel cap");
  }

  // Encode the frame (adds 32-byte header + CRC).
  auto enc = encode_frame(type, session_id_, sequence, payload, max_payload_);
  if (!enc.ok()) return enc.error();

  const auto& frame = enc.value();
  size_t frame_size = frame.size();

  // Credit check BEFORE any socket write (CWE-400).
  if (!credits_.consume(frame_size)) {
    return Err(ErrorCode::ResourceExhausted, "insufficient flow-control credits");
  }

  // Send header + payload as one contiguous write (or loop via transport.send).
  auto s = transport_->send(frame.data(), frame.size());
  if (!s.ok()) {
    // Refund credits on transport failure so the connection isn't stalled.
    credits_.grant(frame_size);
    return s;
  }
  return Ok();
}

Result<Frame> Channel::recv_frame(int recv_timeout_ms) {
  // First, try to decode a complete frame from the existing buffer.
  // framing::decode_frame needs the full frame (header + payload).
  // We scan the buffer for a complete frame starting at read_offset_.
  while (true) {
    size_t available = read_buffer_.size() - read_offset_;
    if (available >= kHeaderSize) {
      // Peek at the header to learn the payload length.
      const uint8_t* hdr = read_buffer_.data() + read_offset_;
      if (get_u32(hdr) != kMagic) {
        // Corrupt stream: drop one byte and resync.
        ++read_offset_;
        continue;
      }
      uint16_t version = get_u16(hdr + 4);
      if (version != kProtocolVersion) {
        ++read_offset_;
        continue;
      }
      uint32_t payload_len = get_u32(hdr + 24);
      if (payload_len > max_payload_) {
        ++read_offset_;
        continue;
      }
      size_t frame_size = kHeaderSize + payload_len;
      if (available >= frame_size) {
        // We have a complete frame. Decode it.
        auto dec = decode_frame(read_buffer_.data() + read_offset_, available,
                                max_payload_);
        if (!dec.ok()) {
          // Bad frame: drop one byte and resync (do not trust the stream).
          ++read_offset_;
          continue;
        }
        // Compact the buffer: remove consumed bytes.
        read_offset_ += dec.value().consumed;
        if (read_offset_ > read_buffer_.size() / 2) {
          read_buffer_.erase(read_buffer_.begin(),
                             read_buffer_.begin() + static_cast<long>(read_offset_));
          read_offset_ = 0;
        }

        // Grant credits back for the payload we just delivered (flow control).
        credits_.grant(dec.value().header.payload_len);
        return dec.value();
      }
    }

    // Buffer doesn't have a complete frame yet; read more from transport.
    if (auto s = fill_buffer(recv_timeout_ms); !s.ok()) {
      return s.error();
    }
  }
}

Status Channel::fill_buffer(int recv_timeout_ms) {
  // Make room: if we've consumed a lot, compact first.
  if (read_offset_ > 0) {
    read_buffer_.erase(read_buffer_.begin(),
                       read_buffer_.begin() + static_cast<long>(read_offset_));
    read_offset_ = 0;
  }

  size_t before = read_buffer_.size();
  read_buffer_.resize(before + kReadChunk);

  auto res = transport_->recv(read_buffer_.data() + before, kReadChunk,
                              recv_timeout_ms);
  if (!res.ok()) {
    read_buffer_.resize(before);
    return res.error();
  }
  size_t got = res.value();
  read_buffer_.resize(before + got);
  return Ok();
}

void Channel::close() {
  if (transport_) {
    transport_->close();
    transport_.reset();
  }
  read_buffer_.clear();
  read_offset_ = 0;
}

}  // namespace p2pgpu
