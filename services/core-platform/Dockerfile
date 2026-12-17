FROM golang:1.27.5
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /usr/local/bin/platform ./cmd/platform
EXPOSE 8082
ENTRYPOINT ["/usr/local/bin/platform"]
