# Copyright (c) 2027 Keymaster Team
# Keymaster - SSH key management system
# This source code is licensed under the MIT license found in the LICENSE file.

# Dropbear, as on routers and NAS boxes, with the login "deploy"
ARG BASE
FROM ${BASE}
RUN apt-get update && apt-get install -y --no-install-recommends dropbear-bin openssh-sftp-server && rm -rf /var/lib/apt/lists/*
RUN mkdir -p /etc/dropbear && useradd -m -s /bin/sh deploy && usermod -p '*' deploy
EXPOSE 22
ENTRYPOINT ["/usr/sbin/dropbear", "-F", "-E", "-R", "-p", "22"]
