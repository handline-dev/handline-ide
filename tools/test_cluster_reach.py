"""tools/cluster-reach.py: which changes run the cluster tests locally."""
import importlib.util
import os
import unittest

spec = importlib.util.spec_from_file_location("cluster_reach", os.path.join(os.path.dirname(__file__), "cluster-reach.py"))
cluster_reach = importlib.util.module_from_spec(spec)
spec.loader.exec_module(cluster_reach)


class Reach(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.dirs = cluster_reach.closure_dirs()

    def hit(self, *paths):
        return cluster_reach.reaches(list(paths), self.dirs)

    def test_a_reads_or_watcher_change_skips(self):
        self.assertEqual(self.hit("go/internal/reads/tasks.go", "go/internal/watcher/foryou.go"), "")

    def test_a_runner_change_runs(self):
        self.assertTrue(self.hit("go/internal/runner/runner.go"))

    def test_the_other_cluster_packages_run(self):
        for pkg in ("nodes", "relay", "cluster", "projectdir", "clustertest"):
            self.assertTrue(self.hit(f"go/internal/{pkg}/x_test.go"), pkg)

    def test_a_package_the_cluster_code_imports_runs(self):
        self.assertTrue(self.hit("go/internal/hlclient/x.go"))
        self.assertTrue(self.hit("go/kit/paths/paths.go"))

    def test_a_daemon_file_runs_but_what_it_imports_for_views_does_not(self):
        self.assertTrue(self.hit("go/internal/daemon/server.go"))
        self.assertEqual(self.hit("go/internal/reads/tasks.go"), "")

    def test_a_binary_main_runs(self):
        self.assertTrue(self.hit("go/cmd/handlined/main.go"))

    def test_what_builds_every_package_runs(self):
        for path in ("go/go.mod", "go/kit/go.sum", "tools/test-go.sh", "contract/spec/x.json"):
            self.assertTrue(self.hit(path), path)

    def test_a_doc_or_app_file_skips(self):
        self.assertEqual(self.hit("docs/x.md", "apps/web/src/a.tsx"), "")

    def test_a_file_under_a_package_belongs_to_it(self):
        self.assertTrue(self.hit("go/internal/runner/testdata/a.json"))
        self.assertEqual(self.hit("go/internal/reads/testdata/a.json"), "")

    def test_the_closure_is_made_of_this_repos_packages(self):
        self.assertFalse([d for d in self.dirs if d.endswith("/internal/reads") or d.endswith("/internal/watcher")])


if __name__ == "__main__":
    unittest.main()
