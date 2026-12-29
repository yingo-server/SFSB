# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN go vet ./... && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/sfsb .

FROM scratch
COPY --from=build /out/sfsb /sfsb
EXPOSE 3008
ENTRYPOINT ["/sfsb"]
CMD ["-listen", ":3008", "-data", "/opt/sms-webhook/messages.jsonl"]
