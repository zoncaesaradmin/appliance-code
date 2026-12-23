import email.message
import socket
import ssl
import unittest
from unittest.mock import patch

from dev_registry_hosts import host_flags


def dns_record(address):
    return socket.AF_INET, socket.SOCK_STREAM, 6, "", (address, 0)


class RegistryHostsTest(unittest.TestCase):
    @patch("dev_registry_hosts.socket.getaddrinfo")
    @patch("dev_registry_hosts.http.client.HTTPSConnection")
    def test_lan_ip_with_a_named_token_realm(self, connect, resolve):
        response = connect.return_value.getresponse.return_value
        response.status = 401
        response.headers = email.message.Message()
        response.headers["WWW-Authenticate"] = (
            'Bearer realm="https://tokens.example.internal/api/v1/registry/token",'
            'service="artifact-server",scope=""'
        )
        resolve.return_value = [dns_record("192.0.2.15")] * 2

        self.assertEqual(
            list(host_flags("192.0.2.15", False)),
            ["--add-host=tokens.example.internal:192.0.2.15"],
        )
        connect.return_value.request.assert_called_once_with("GET", "/v2/")
        self.assertEqual(connect.call_args.args, ("192.0.2.15", 443))
        self.assertEqual(connect.call_args.kwargs["context"].verify_mode, ssl.CERT_NONE)
        resolve.assert_called_once_with("tokens.example.internal", None, type=socket.SOCK_STREAM)

    @patch("dev_registry_hosts.socket.getaddrinfo")
    @patch("dev_registry_hosts.http.client.HTTPSConnection")
    def test_basic_registry_keeps_its_hostname_and_tls_policy(self, connect, resolve):
        response = connect.return_value.getresponse.return_value
        response.status = 401
        response.headers = email.message.Message()
        response.headers["WWW-Authenticate"] = 'Basic realm="Registry"'
        resolve.return_value = [dns_record("192.0.2.16")]

        self.assertEqual(
            list(host_flags("registry.example.internal:5443", True)),
            ["--add-host=registry.example.internal:192.0.2.16"],
        )
        self.assertEqual(connect.call_args.args, ("registry.example.internal", 5443))
        self.assertEqual(connect.call_args.kwargs["context"].verify_mode, ssl.CERT_REQUIRED)

    @patch("dev_registry_hosts.socket.getaddrinfo", side_effect=socket.gaierror("name not found"))
    @patch("dev_registry_hosts.token_host", return_value="tokens.example.internal")
    def test_unresolvable_token_host_fails_on_the_build_host(self, _token_host, _resolve):
        with self.assertRaisesRegex(RuntimeError, "build host cannot resolve tokens.example.internal"):
            list(host_flags("192.0.2.15", True))


if __name__ == "__main__":
    unittest.main()
