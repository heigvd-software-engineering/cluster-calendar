FROM golang:1.27 AS build
WORKDIR /src
COPY . .
RUN go vet ./... && go test ./...
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /cluster-calendar .

FROM scratch
COPY --from=build /cluster-calendar /cluster-calendar
# Not root
USER 65532
EXPOSE 8080
ENTRYPOINT ["/cluster-calendar"]
