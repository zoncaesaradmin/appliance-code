#!/usr/bin/env python3
"""Tests for resolve-pack-artifacts catalog resolution."""

from __future__ import annotations

import subprocess
import sys
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
RESOLVER = ROOT / "scripts" / "lib" / "resolve-pack-artifacts.py"
METADATA = ROOT / "metadata-bundle" / "base"


class ResolvePackArtifactsTest(unittest.TestCase):
    def _resolve(self, *packs: str) -> set[str]:
        out = subprocess.check_output(
            [
                sys.executable,
                str(RESOLVER),
                "--metadata-root",
                str(METADATA),
                *packs,
            ],
            text=True,
        ).strip()
        return set(out.split()) if out else set()

    def test_foundation_excludes_optional_platform_services(self):
        arts = self._resolve("foundation")
        self.assertIn("control-plane-image", arts)
        self.assertIn("ui-image", arts)
        self.assertIn("postgis-image", arts)
        self.assertIn("blob-storage-image", arts)
        self.assertIn("message-broker-image", arts)
        self.assertIn("host-agent-daemon", arts)
        self.assertIn("mdns-host-packages", arts)
        self.assertNotIn("artifact-server-image", arts)
        self.assertNotIn("coredns-image", arts)
        self.assertNotIn("host-agent-image", arts)
        self.assertNotIn("inference-runtime-image", arts)

    def test_foundation_plus_acc_llm(self):
        arts = self._resolve("foundation", "acc-llm")
        self.assertIn("inference-runtime-image", arts)
        self.assertNotIn("open-webui-image", arts)
        self.assertNotIn("open-webui-gateway-image", arts)
        self.assertIn("inference-manager-image", arts)
        self.assertIn("appliance-inference-chart", arts)
        self.assertNotIn("artifact-server-image", arts)
        self.assertNotIn("host-agent-image", arts)

    def test_foundation_plus_acc_llm_plus_open_webui(self):
        arts = self._resolve("foundation", "acc-llm", "open-webui")
        self.assertIn("inference-runtime-image", arts)
        self.assertIn("open-webui-image", arts)
        self.assertIn("open-webui-gateway-image", arts)
        self.assertIn("inference-manager-image", arts)
        self.assertIn("appliance-inference-chart", arts)

    def test_storage_network_includes_registry(self):
        arts = self._resolve("foundation", "storage-network")
        self.assertIn("artifact-server-image", arts)
        self.assertIn("appliance-registry-chart", arts)
        self.assertNotIn("coredns-image", arts)

    def test_deviceuser_includes_host_agent_image(self):
        arts = self._resolve("foundation", "deviceuser")
        self.assertIn("host-agent-image", arts)
        self.assertIn("coredns-image", arts)
        self.assertIn("appliance-dns-chart", arts)

    def test_geo_stack_includes_postgis(self):
        arts = self._resolve("foundation", "geo-stack")
        self.assertIn("postgis-image", arts)

    def test_application_profile_packs_supply_auth_and_provider_runtime(self):
        # provider-core now selects app-stack for application identity; packs
        # provide artifacts; provider-core selects the existing OTP consumer.
        arts = self._resolve("foundation", "provider-stack", "app-stack")
        self.assertTrue({
            "postgis-image", "offering-svc-image", "provider-svc-image",
            "application-identity-image", "auth-service-image", "channel-integration-image",
        }.issubset(arts))

    def test_shell_exports(self):
        out = subprocess.check_output(
            [
                sys.executable,
                str(RESOLVER),
                "--shell-exports",
                "--metadata-root",
                str(METADATA),
                "foundation",
                "acc-llm",
            ],
            text=True,
        )
        self.assertIn("NEED_ARTIFACT_SERVER_IMAGE=0", out)
        self.assertIn("NEED_HOST_AGENT_IMAGE=0", out)
        self.assertIn("NEED_HOST_AGENT_BINARY=1", out)
        self.assertIn("NEED_INFERENCE_RUNTIME_IMAGE=1", out)
        self.assertIn("NEED_INFERENCE_MANAGER_IMAGE=1", out)
        self.assertIn("NEED_CONTROL_PLANE_IMAGE=1", out)
        self.assertIn("NEED_OPEN_WEBUI_IMAGE=0", out)


if __name__ == "__main__":
    unittest.main()
