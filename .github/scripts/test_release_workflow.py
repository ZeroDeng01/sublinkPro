from pathlib import Path
import re
import unittest


WORKFLOW = Path(__file__).resolve().parents[1] / "workflows" / "build-release.yml"
ROOT = WORKFLOW.parents[2]


class ReleaseWorkflowTests(unittest.TestCase):
    def test_binary_merge_checks_the_matrix_when_preview_preparation_is_skipped(self):
        merge_job = re.search(r"^  merge-binaries:\n((?:    [^\n]*\n|\n)*)", WORKFLOW.read_text(), re.MULTILINE)
        self.assertIsNotNone(merge_job)
        self.assertRegex(merge_job[1], r"(?m)^    needs: build-go-binaries$")
        self.assertRegex(
            merge_job[1],
            r"(?m)^    if:\s+(?:>-\s+)?(?:\$\{\{\s+)?!cancelled\(\)\s+&&\s+"
            r"needs\.build-go-binaries\.result\s+==\s+'success'(?:\s+\}\})?$",
        )

    def test_rolling_preview_promotion_is_serialized_after_publication(self):
        alias_job = re.search(r"^  publish-preview-alias:\n((?:    [^\n]*\n|\n)*)", WORKFLOW.read_text(), re.MULTILINE)
        self.assertIsNotNone(alias_job)
        config = alias_job[1]
        self.assertIn("needs: [prepare-preview, release]", config)
        self.assertIn("github.ref == 'refs/heads/main'", config)
        self.assertIn("needs.release.result == 'success' || needs.prepare-preview.outputs.published == 'true'", config)
        self.assertIn("group: docker-preview-alias\n      cancel-in-progress: false", config)

    def test_docker_job_uses_release_dockerfile_and_linux_binaries(self):
        docker_job = re.search(r"^  build-docker:\n((?:    [^\n]*\n|\n)*)", WORKFLOW.read_text(), re.MULTILINE)
        self.assertIsNotNone(docker_job)
        self.assertIn("-f release.Dockerfile ", docker_job[1])
        self.assertIn("pattern: binary-linux-*\n          path: build/\n          merge-multiple: true", docker_job[1])
        self.assertNotIn("name: go-binaries", docker_job[1])
        self.assertNotIn("name: frontend-dist", docker_job[1])

    def test_runtime_stages_do_not_copy_artifact_directories(self):
        for name in ("Dockerfile", "release.Dockerfile"):
            with self.subTest(dockerfile=name):
                runtime = re.split(r"^FROM\s", (ROOT / name).read_text(), flags=re.MULTILINE)[-1]
                self.assertNotRegex(runtime, r"(?m)^(?:COPY|ADD)\b[^\n]*[\t /](?:build|static)/?(?=[\t ]|$)")

    def test_runtime_stages_install_database_backup_clients(self):
        required_packages = {"postgresql-client", "mariadb-client", "mariadb-connector-c"}
        for name in ("Dockerfile", "release.Dockerfile"):
            with self.subTest(dockerfile=name):
                runtime = re.split(r"^FROM\s", (ROOT / name).read_text(), flags=re.MULTILINE)[-1]
                install_commands = re.findall(r"(?m)^RUN apk add --no-cache ([^&\n]+)", runtime)
                installed_packages = set(" ".join(install_commands).split())
                self.assertEqual(required_packages - installed_packages, set())
