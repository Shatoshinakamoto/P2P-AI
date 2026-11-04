# C++ node image selected by NODE_LANG=cpp.
FROM ubuntu:26.04@sha256:6a06111c3b0a8600feadb270aec771dc239bf407b25625f93f44ab00e11f4d3c AS build
ENV DEBIAN_FRONTEND=noninteractive
RUN apt-get update && apt-get install -y --no-install-recommends cmake ninja-build g++ ca-certificates libssl-dev && rm -rf /var/lib/apt/lists/*
WORKDIR /src
COPY P2P-AI-Nodes/CPP/ ./
RUN cmake -S . -B build -G Ninja -DCMAKE_BUILD_TYPE=Release && cmake --build build --target p2pnode

FROM ubuntu:26.04@sha256:6a06111c3b0a8600feadb270aec771dc239bf407b25625f93f44ab00e11f4d3c
RUN apt-get update && apt-get install -y --no-install-recommends libstdc++6 libgcc-s1 zlib1g libssl3 ca-certificates && rm -rf /var/lib/apt/lists/*
RUN useradd --system --uid 10001 --no-create-home p2p && mkdir -p /data && chown 10001:10001 /data
WORKDIR /app
COPY --from=build /src/build/p2pnode /usr/local/bin/p2pnode
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/p2pnode"]
CMD ["--version"]
