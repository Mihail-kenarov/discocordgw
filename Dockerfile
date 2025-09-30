FROM alpine:latest

# Add CA certificates (common for HTTPS)
RUN apk --no-cache add ca-certificates

WORKDIR /root/

# Copy the pre-built binary from the CI build stage
COPY discocord_gw .

# Make sure it’s executable
RUN chmod +x ./discocord_gw

EXPOSE 8080
CMD ["./discocord_gw"]
