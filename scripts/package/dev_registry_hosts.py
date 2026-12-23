#!/usr/bin/env python3
"""Resolve the LAN registry and its token realm in the build host's DNS scope."""

import http.client
import ipaddress
import os
import re
import socket
import ssl
import sys
import urllib.parse


def https_origin(url):
    origin = urllib.parse.urlsplit(url)
    host = origin.hostname
    if origin.scheme != "https" or not host or origin.username is not None or origin.password is not None:
        raise ValueError("expected an HTTPS registry or token realm without credentials")
    try:
        ipaddress.ip_address(host)
    except ValueError:
        if not re.fullmatch(r"[a-zA-Z0-9][a-zA-Z0-9.-]*", host):
            raise ValueError("invalid registry or token realm hostname") from None
    return host, origin.port or 443


def token_host(host, port, verify_tls):
    context = ssl.create_default_context()
    if not verify_tls:
        context.check_hostname = False
        context.verify_mode = ssl.CERT_NONE
    connection = http.client.HTTPSConnection(host, port, timeout=10, context=context)
    try:
        connection.request("GET", "/v2/")
        response = connection.getresponse()
        if response.status == 200:
            return None
        if response.status != 401:
            raise RuntimeError(f"registry /v2/ returned HTTP {response.status}")
        challenges = response.headers.get_all("WWW-Authenticate", [])
        for challenge in challenges:
            bearer = re.search(r"(?:^|,)\s*Bearer\s+(.*)", challenge, re.IGNORECASE)
            if bearer:
                realm = re.search(r'(?:^|,)\s*realm\s*=\s*"([^"]+)"', bearer.group(1), re.IGNORECASE)
                if not realm:
                    raise ValueError("registry bearer challenge has no token realm")
                return https_origin(realm.group(1))[0]
        if any(re.match(r"\s*Basic\s", challenge, re.IGNORECASE) for challenge in challenges):
            return None
        raise RuntimeError("registry /v2/ returned no supported authentication challenge")
    finally:
        connection.close()


def host_flags(registry, verify_tls):
    registry_host, port = https_origin(f"https://{registry}")
    auth_host = token_host(registry_host, port, verify_tls)
    for host in dict.fromkeys((registry_host, auth_host)):
        if host is None:
            continue
        try:
            ipaddress.ip_address(host)
        except ValueError:
            try:
                records = socket.getaddrinfo(host, None, type=socket.SOCK_STREAM)
            except socket.gaierror as exc:
                raise RuntimeError(f"build host cannot resolve {host}: {exc}") from exc
            addresses = dict.fromkeys(ipaddress.ip_address(record[4][0]) for record in records)
            if not addresses:
                raise RuntimeError(f"build host cannot resolve {host}")
            for address in addresses:
                yield f"--add-host={host}:{address}"


if __name__ == "__main__":
    try:
        verify = os.environ.get("DEV_REGISTRY_TLS_VERIFY", "true").lower() not in {"0", "false", "no", "off"}
        flags = list(host_flags(os.environ["DEV_REGISTRY_HOST"], verify))
    except (KeyError, ValueError, OSError, RuntimeError, http.client.HTTPException) as error:
        sys.exit(f"dev-run: could not prepare LAN registry DNS: {error}")
    print("\n".join(flags))
