# Copyright (c) 2027 Keymaster Team
# Keymaster - SSH key management system
# This source code is licensed under the MIT license found in the LICENSE file.

# TinySSH, which knows no options in authorized_keys, with the login "deploy"
ARG BASE
FROM ${BASE}
RUN apt-get update && apt-get install -y --no-install-recommends tinysshd openssh-sftp-server socat && rm -rf /var/lib/apt/lists/*
RUN rm -rf /etc/tinyssh/sshkeydir && mkdir -p /etc/tinyssh && tinysshd-makekey /etc/tinyssh/sshkeydir && useradd -m -s /bin/sh deploy && usermod -p '*' deploy
EXPOSE 22
ENTRYPOINT ["socat", "TCP-LISTEN:22,fork,reuseaddr", "EXEC:/usr/sbin/tinysshd -v -x sftp=/usr/lib/openssh/sftp-server /etc/tinyssh/sshkeydir"]
