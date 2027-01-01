FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY examples/ examples/
COPY notices.sh .
ENV CGO_ENABLED=0
RUN go test ./... && go build -trimpath -ldflags="-s -w" -o /out/isotopo . && sh notices.sh /out/notices

FROM scratch
LABEL org.opencontainers.image.source="https://github.com/NexusFox88/kroki-isotopo"
COPY --from=build /out/ /
COPY LICENSE /notices/LICENSE
COPY FONT-LICENSE.txt /notices/FONT-LICENSE.txt
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/isotopo"]
