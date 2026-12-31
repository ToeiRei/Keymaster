# Copyright (c) 2027 Keymaster Team
# Keymaster - SSH key management system
# This source code is licensed under the MIT license found in the LICENSE file.

# OpenWrt, whose Dropbear takes the keys of root from /etc/dropbear
ARG BASE
FROM ${BASE}
RUN mkdir -p /var/lock /var/run; if command -v apk; then apk update; apk add openssh-sftp-server; else opkg update; opkg install openssh-sftp-server; fi
# without a password it would let everyone in
RUN sed -i 's|^root:[^:]*:|root:*:|' /etc/shadow
EXPOSE 22
ENTRYPOINT ["/usr/sbin/dropbear", "-F", "-E", "-R", "-p", "22"]
