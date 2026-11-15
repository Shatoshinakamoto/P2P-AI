# Test harness only: time a name lookup and a TCP connect to a Compose service from inside its network.
import socket
import sys
import time

host, port = sys.argv[1], int(sys.argv[2])
t0 = time.monotonic()
try:
    addrs = socket.getaddrinfo(host, port, type=socket.SOCK_STREAM)
    res = "ok %s" % addrs[0][4][0]
except OSError as e:
    res = "error %s" % e
t1 = time.monotonic()
print("lookup %s: %.3f s (%s)" % (host, t1 - t0, res))
if res.startswith("ok"):
    s = socket.socket()
    s.settimeout(10)
    t2 = time.monotonic()
    try:
        s.connect((addrs[0][4][0], port))
        c = "connected"
    except OSError as e:
        c = "error %s" % e
    print("connect: %.3f s (%s)" % (time.monotonic() - t2, c))
