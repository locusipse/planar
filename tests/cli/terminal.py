"""A program run in a pseudo-terminal: keys are sent to it, and what it draws
is read without the escape sequences."""
import fcntl
import os
import pty
import re
import select
import signal
import struct
import subprocess
import termios
import time

ESCAPES = re.compile(r"\x1b(\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)|[P_^][^\x1b]*\x1b\\|.)|[\r\x00-\x08\x0b-\x1f]")


class Terminal:
    def __init__(self, argv, cwd, env, rows=40, cols=160, controlling=False):
        """With controlling, it is the program's controlling terminal, so that Ctrl-C typed here interrupts. The
        terminal is then gone when the program ends, and its mode cannot be read."""
        self.master, slave = pty.openpty()
        self.rows, self.cols = rows, cols
        self.resize(slave)
        self.mode = termios.tcgetattr(slave)
        self.process = subprocess.Popen(argv, cwd=cwd, env=dict(env, TERM="xterm", NO_COLOR="1"), stdin=slave,
                                        stdout=slave, stderr=slave, start_new_session=True,
                                        preexec_fn=(lambda: fcntl.ioctl(0, termios.TIOCSCTTY, 0)) if controlling else None)
        self.slave = slave  # held open, to read the terminal's mode afterwards
        self.raw = b""
        self.seen = 0  # where the next wait looks from, in the text

    def resize(self, fd):
        fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", self.rows, self.cols, 0, 0))

    def repaint(self):
        """A screen is drawn as what changed since it was last drawn, so words may arrive in pieces. A new size has it
        drawn whole."""
        self.cols ^= 1
        self.resize(self.master)
        self.process.send_signal(signal.SIGWINCH)

    @property
    def text(self):
        return ESCAPES.sub(" ", self.raw.decode("utf-8", "replace"))

    def read(self, wait):
        if not select.select([self.master], [], [], wait)[0]:
            return False
        try:
            data = os.read(self.master, 65536)
        except OSError:
            data = b""
        self.raw += data
        return bool(data)

    def wait_for(self, words, timeout=60):
        """Read until the words are drawn, after what an earlier wait matched. Spacing is not compared."""
        pattern = re.compile(r"\s*".join(map(re.escape, words.split())))
        deadline = time.monotonic() + timeout
        repaint = time.monotonic() + 1
        while True:
            found = pattern.search(self.text, self.seen)
            if found:
                self.seen = found.end()
                return
            self.read(0.1)
            if time.monotonic() > deadline or self.process.poll() is not None and not pattern.search(self.text, self.seen):
                raise AssertionError("never drew %r; the end of what was drawn:\n%s" % (words, self.text[-4000:]))
            if time.monotonic() > repaint and self.process.poll() is None:
                self.repaint()
                repaint = time.monotonic() + 1

    def send(self, keys, pause=0.2):
        os.write(self.master, keys.encode())
        self.pause(pause)

    def pause(self, seconds=0.8):
        """The screen takes no action for half a second after another program had the terminal."""
        deadline = time.monotonic() + seconds
        while time.monotonic() < deadline:
            self.read(0.02)

    def restored(self):
        """Whether the terminal's mode is as it was. macOS notes input still to be read in PENDIN, which is no mode."""
        now, was = termios.tcgetattr(self.slave), list(self.mode)
        for mode in (now, was):
            mode[3] &= ~getattr(termios, "PENDIN", 0)
        return now == was

    def exit(self, timeout=60):
        """Wait for the program to end and return its exit code."""
        deadline = time.monotonic() + timeout
        while self.process.poll() is None:
            if time.monotonic() > deadline:
                raise AssertionError("still running:\n" + self.text[-4000:])
            self.read(0.1)
        while self.read(0.05):
            pass
        return self.process.returncode

    def close(self):
        if self.process.poll() is None:
            self.process.kill()  # the program this test started
            self.process.wait()
        os.close(self.slave)
        os.close(self.master)
