# Lab image (Step 9a): the statically linked binary built offline by `make image`.
# The build context is .runtime/bin; nothing is fetched.
FROM scratch
COPY ok-control-plane /ok-control-plane
USER 65532:65532
ENTRYPOINT ["/ok-control-plane"]
