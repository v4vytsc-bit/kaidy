package internal

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestWaitForMPVPlaybackStartSkipsNonIPCPlayers(t *testing.T) {
	timeout := MpvPlaybackStartTimeoutDuration(nil)
	if !WaitForMPVPlaybackStart("android-intent", timeout) {
		t.Fatal("expected android-intent playback wait to succeed immediately")
	}
	if !WaitForMPVPlaybackStart("external-vlc", timeout) {
		t.Fatal("expected external-vlc playback wait to succeed immediately")
	}
	if !WaitForMPVPlaybackStart("", timeout) {
		t.Fatal("expected empty socket playback wait to succeed immediately")
	}
}

func TestIsVLCPlayerAndBuildVLCArgs(t *testing.T) {
	if !IsVLCPlayer("vlc", "/usr/bin/vlc") {
		t.Fatal("expected IsVLCPlayer true for vlc")
	}
	if IsVLCPlayer("mpv", "/usr/bin/mpv") {
		t.Fatal("expected IsVLCPlayer false for mpv")
	}
	got := BuildVLCArgs("https://cdn.example.com/ep1.m3u8", "Frieren - Ep 1", "https://ref.example.com/", "https://cdn.example.com/sub.vtt", 95)
	want := []string{
		"--play-and-exit",
		"--meta-title=Frieren - Ep 1",
		"--http-referrer=https://ref.example.com/",
		"--http-user-agent=Mozilla/5.0",
		"--sub-file=https://cdn.example.com/sub.vtt",
		"--start-time=95",
		"https://cdn.example.com/ep1.m3u8",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("BuildVLCArgs() = %v, want %v", got, want)
	}
}

func TestMpvPlaybackStartTimeoutDurationUsesConfig(t *testing.T) {
	config := PopulateConfig(map[string]string{
		"MpvPlaybackStartTimeout": "45",
	})
	if got := MpvPlaybackStartTimeoutDuration(&config); got != 45*time.Second {
		t.Fatalf("expected 45s timeout, got %s", got)
	}
}

func TestIsMPVConnectionGoneError(t *testing.T) {
	for _, message := range []string{
		"dial unix /tmp/kaidy: connect: connection refused",
		"dial unix /tmp/kaidy: connect: no such file or directory",
		"open \\\\.\\pipe\\kaidy: The system cannot find the file specified.",
		"read \\\\.\\pipe\\kaidy: The pipe has been ended.",
		"write \\\\.\\pipe\\kaidy: The pipe is being closed.",
		"read \\\\.\\pipe\\kaidy: No process is on the other end of the pipe.",
	} {
		if !isMPVConnectionGoneError(errors.New(message)) {
			t.Fatalf("expected gone error for %q", message)
		}
	}

	if isMPVConnectionGoneError(errors.New("i/o timeout")) {
		t.Fatal("did not expect timeout to be treated as closed connection")
	}
}
