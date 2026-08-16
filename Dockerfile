# Build the service, then ship nothing but the binary.
FROM golang:1.22 AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOOS=linux GOTOOLCHAIN=local GOFLAGS=-trimpath
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN go build -ldflags="-s -w" -o /out/farecut ./cmd/farecut
RUN go vet ./... && go test -count=1 ./...

FROM scratch AS runtime
COPY --from=build /out/farecut /farecut
# The service keeps the day in memory and speaks plain HTTP with no
# authentication of its own: it is meant to sit behind a gateway that
# terminates TLS and authenticates the gate estate.
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/farecut"]
CMD ["serve", "-addr", ":8080"]
