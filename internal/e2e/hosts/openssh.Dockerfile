# Copyright (c) 2027 Keymaster Team
# Keymaster - SSH key management system
# This source code is licensed under the MIT license found in the LICENSE file.

# An OpenSSH server as the distribution ships it, with the login "deploy"
ARG BASE
FROM ${BASE}
RUN set -e; \
    if command -v apt-get; then apt-get update; apt-get install -y --no-install-recommends openssh-server; \
    elif command -v apk; then apk add --no-cache openssh shadow; \
    elif command -v dnf; then dnf install -y openssh-server shadow-utils; \
    elif command -v zypper; then zypper -n install openssh shadow; \
    elif command -v pacman; then pacman -Sy --noconfirm openssh; \
    fi; \
    mkdir -p /run/sshd; ssh-keygen -A; useradd -m -s /bin/sh deploy; usermod -p '*' deploy
EXPOSE 22
ENTRYPOINT ["/usr/sbin/sshd", "-D", "-e"]
