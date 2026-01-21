FROM gcr.io/distroless/static-debian11
WORKDIR /app
COPY . .
CMD ["./app"]
