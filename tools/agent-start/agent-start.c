// agent-start: runs argv[1..] so that macOS files it, and every program it starts, under this bundle (Handline Agent) and not under
// the app that started it: a permission Handline holds is not an agent's, and a window an agent's program raises names this bundle.
// It starts itself again with the responsibility disclaimed, so it is its own responsible process, then runs the command, passes the
// signals that ask it to stop on to it, and ends as it ends. What the command leaves running (a tmux server) stays filed here after
// this process is gone. Its bytes decide the grants a person gives it: build.sh stamps its version from this file's hash.
#include <errno.h>
#include <mach-o/dyld.h>
#include <signal.h>
#include <spawn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/wait.h>
#include <unistd.h>

extern char **environ;
// libSystem's own, with no header: the spawned process is its own responsible process for macOS privacy.
int responsibility_spawnattrs_setdisclaim(posix_spawnattr_t *attrs, int disclaim);

static const char *again = "HANDLINE_AGENT_START_DISCLAIMED";
static pid_t child;

static void pass(int sig) {
  if (child > 0) kill(child, sig);
}

int main(int argc, char **argv) {
  if (argc < 2) {
    fprintf(stderr, "usage: agent-start <command> [args...]\n");
    return 2;
  }
  posix_spawnattr_t attrs;
  posix_spawnattr_init(&attrs);
  if (!getenv(again)) {
    char self[4096];
    uint32_t size = sizeof self;
    if (_NSGetExecutablePath(self, &size) != 0) return 126;
    setenv(again, "1", 1);
    posix_spawnattr_setflags(&attrs, POSIX_SPAWN_SETEXEC);
    if (responsibility_spawnattrs_setdisclaim(&attrs, 1) != 0)
      fprintf(stderr, "agent-start: macOS took no disclaim: the command runs under the app that started it\n");
    int err = posix_spawn(NULL, self, NULL, &attrs, argv, environ);
    fprintf(stderr, "agent-start: %s\n", strerror(err));
    return 126;
  }
  unsetenv(again);
  // The signals passed on are held until their handlers are set, and the command starts with none held.
  sigset_t stop, none;
  sigemptyset(&stop);
  sigaddset(&stop, SIGTERM);
  sigaddset(&stop, SIGINT);
  sigaddset(&stop, SIGHUP);
  sigemptyset(&none);
  sigprocmask(SIG_BLOCK, &stop, NULL);
  posix_spawnattr_setsigmask(&attrs, &none);
  posix_spawnattr_setflags(&attrs, POSIX_SPAWN_SETSIGMASK);
  int err = posix_spawnp(&child, argv[1], NULL, &attrs, argv + 1, environ);
  if (err) {
    fprintf(stderr, "agent-start: %s: %s\n", argv[1], strerror(err));
    return err == ENOENT ? 127 : 126;
  }
  signal(SIGTERM, pass);
  signal(SIGINT, pass);
  signal(SIGHUP, pass);
  sigprocmask(SIG_UNBLOCK, &stop, NULL);
  int status;
  while (waitpid(child, &status, 0) < 0) {
    if (errno != EINTR) return 1;
  }
  if (WIFSIGNALED(status)) {
    signal(WTERMSIG(status), SIG_DFL);
    raise(WTERMSIG(status));
    return 128 + WTERMSIG(status);
  }
  return WEXITSTATUS(status);
}
