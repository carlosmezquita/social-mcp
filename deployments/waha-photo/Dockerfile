ARG WAHA_BASE
FROM ${WAHA_BASE} AS gateway
FROM golang:1.26.10-bookworm AS build
COPY --from=gateway /app/gows /tmp/upstream-gows
RUN go version -m /tmp/upstream-gows | grep -Fq 'vcs.revision=50b091b8a85abaf8c6549fbb37953cf1eb8af90b' && rm /tmp/upstream-gows
RUN apt-get update -qq && apt-get install -y --no-install-recommends libvips-dev protobuf-compiler >/dev/null && rm -rf /var/lib/apt/lists/*
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12 && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.0
WORKDIR /src
RUN git init -q && git fetch -q --depth=1 https://github.com/devlikeapro/gows-plus.git 50b091b8a85abaf8c6549fbb37953cf1eb8af90b && git checkout -q --detach FETCH_HEAD
COPY default.patch native-all.patch waha-native-all.patch /tmp/
RUN git apply --check /tmp/default.patch && git apply /tmp/default.patch && git apply --check /tmp/native-all.patch && git apply /tmp/native-all.patch && make build-proto
WORKDIR /src/src
RUN go mod download && go test ./media ./server && go build -o /out/gows .
WORKDIR /waha
COPY --from=gateway /app/dist/api/chatting.controller.js dist/api/chatting.controller.js
COPY --from=gateway /app/dist/core/engines/gows/session.gows.core.js dist/core/engines/gows/session.gows.core.js
RUN git apply --check /tmp/waha-native-all.patch && git apply /tmp/waha-native-all.patch
FROM gateway
COPY --from=build /waha/dist/ /app/dist/
COPY --from=build /out/gows /app/gows
