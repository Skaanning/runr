package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Skaanning/runr/internal/config"
)

// mainEnv makes the test binary act like runr itself, e.g. as a session
// host started by the code under test (os.Executable).
const mainEnv = "RUNR_TEST_MAIN"

// sleepEnv makes the test binary a project's program: it prints the
// variable's value, then sleeps for a minute. Checked first: a host's
// projects inherit mainEnv.
const sleepEnv = "RUNR_TEST_SLEEP"

// exitEnv makes the test binary a command that prints "child ran" and
// exits with the variable's value as its code (runr capture, runr exec).
const exitEnv = "RUNR_TEST_EXIT"

// printEnv makes the test binary a command that prints its working
// directory ("dir=…") and the variables named in the value, comma-separated
// ("KEY=value", or "KEY unset"), for runr exec.
const printEnv = "RUNR_TEST_PRINTENV"

func TestMain(m *testing.M) {
	tmp := ""
	if os.Getenv(config.LocalEnvVar) == "" {
		// Never the user's own personal settings, also in tests that don't
		// call testEnv (helper processes inherit it).
		var err error
		if tmp, err = os.MkdirTemp("", "runr-test-local-"); err != nil {
			panic(err)
		}
		os.Setenv(config.LocalEnvVar, filepath.Join(tmp, "local.toml"))
	}
	if text := os.Getenv(sleepEnv); text != "" {
		fmt.Println(text)
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	if keys := os.Getenv(printEnv); keys != "" {
		wd, _ := os.Getwd()
		fmt.Println("dir=" + wd)
		for _, k := range strings.Split(keys, ",") {
			if v, ok := os.LookupEnv(k); ok {
				fmt.Println(k + "=" + v)
			} else {
				fmt.Println(k + " unset")
			}
		}
		os.Exit(0)
	}
	if code := os.Getenv(exitEnv); code != "" {
		fmt.Println("child ran")
		n, _ := strconv.Atoi(code)
		os.Exit(n)
	}
	if os.Getenv(mainEnv) != "" {
		main()
		os.Exit(0)
	}
	testHelpers()
	code := m.Run()
	if tmp != "" {
		os.RemoveAll(tmp)
	}
	os.Exit(code)
}
