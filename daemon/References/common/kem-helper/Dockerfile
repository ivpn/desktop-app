# Builds kem-helper for Linux (amd64) against glibc 2.17 (manylinux2014, CentOS 7 based).
# Algorithms and liboqs version are taken from liboqs.conf.
#
# Build image:
#   docker build --tag ivpn-kem-helper .
#
# Test the binary interactively (inside the container):
#   docker run --rm -it ivpn-kem-helper bash
#     ./_out_linux/kem-helper-bin/kem-helper version
#     ./_out_linux/kem-helper-bin/kem-helper list_kems
#     ldd --version | head -1                                       # glibc of the build system
#     objdump -T ./_out_linux/kem-helper-bin/kem-helper | grep -o 'GLIBC_[0-9.]*' | sort -Vu | tail -1   # max glibc required by the binary
#     ./test/test.sh ML-KEM-1024 ./_out_linux/kem-helper-bin/kem-helper   # round-trip test (genkeys -> encpsk -> decpsk)
#     exit
#
# Copy the binary to the host:
#   docker run --rm ivpn-kem-helper sha256sum ./_out_linux/kem-helper-bin/kem-helper   # SHA-256 of the binary in the image
#   docker create --name ivpn-kem-helper-container ivpn-kem-helper
#   docker cp ivpn-kem-helper-container:/app/_out_linux/kem-helper-bin/kem-helper .
#   docker rm ivpn-kem-helper-container

# The image is pinned by digest (the tag is informational only), so every build uses exactly the same image.
FROM quay.io/pypa/manylinux2014_x86_64:2026.12.11-1@sha256:87d00d62fe5a878c2ac82a1b6dd025b930ff665db6204298eff11f5d13cd0c35

# gcc, cmake and git are part of the image; only ninja is missing
RUN pipx install ninja

WORKDIR /app
COPY . .

RUN ./build.sh
