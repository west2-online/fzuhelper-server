/*
Copyright 2024 The west2-online Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package logger

import (
	"fmt"
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	. "github.com/bytedance/mockey"
	"github.com/bytedance/sonic"
	. "github.com/smartystreets/goconvey/convey"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/west2-online/fzuhelper-server/pkg/constants"
)

var service = "svc"

func closeLogFiles() {
	for _, handler := range []*atomic.Value{&logFileHandler, &stdErrFileHandler} {
		if f, ok := handler.Load().(*os.File); ok && f != nil {
			runtime.SetFinalizer(f, nil)
			_ = f.Close()
		}
	}
}

func Test_updateLogger(t *testing.T) {
	dir := t.TempDir()
	defer closeLogFiles()

	now := time.Now()
	date := now.Format("2006-01-02")

	PatchConvey("Test updateLogger", t, func() {
		Mock(getCurrentDirectory).Return(dir, nil).Build()
		Mock(time.Now).Return(now).Build()
		control.updateLogger(service)
		infoMsg := "info"
		errorMsg := "error"
		Info(infoMsg)
		Error(errorMsg)

		PatchConvey("Try open file and read all", func() {
			logPath := fmt.Sprintf(constants.LogFilePathTemplate, dir, constants.LogFilePath, date, service)
			stderrPath := fmt.Sprintf(constants.ErrorLogFilePathTemplate, dir, constants.LogFilePath, date, service)
			infoLogB, err := os.ReadFile(logPath)
			So(err, ShouldBeNil)
			errorLogB, err := os.ReadFile(stderrPath)
			So(err, ShouldBeNil)

			PatchConvey("Check result", func() {
				type Result struct {
					Level   string `json:"level"`
					Msg     string `json:"msg"`
					Service string `json:"service"`
					Source  string `json:"source"`
				}
				var infoResult, errorResult Result
				So(sonic.Unmarshal(infoLogB, &infoResult), ShouldBeNil)
				So(sonic.Unmarshal(errorLogB, &errorResult), ShouldBeNil)

				So(infoResult.Level, ShouldEqual, "INFO")
				So(errorResult.Level, ShouldEqual, "ERROR")
				So(infoResult.Msg, ShouldEqual, "info")
				So(errorResult.Msg, ShouldEqual, "error")
				So(infoResult.Service, ShouldEqual, "svc")
				So(errorResult.Service, ShouldEqual, "svc")
				So(infoResult.Source, ShouldEqual, "app-svc")
				So(errorResult.Source, ShouldEqual, "app-svc")
			})
		})
	})
}

func Test_scheduleUpdateLogger(t *testing.T) {
	dir := t.TempDir()
	defer closeLogFiles()

	now := time.Date(2026, 12, 7, 23, 59, 59, 0, time.UTC)
	date := now.Format("2006-01-02")
	logPath := fmt.Sprintf(constants.LogFilePathTemplate, dir, constants.LogFilePath, date, service)
	stderrPath := fmt.Sprintf(constants.ErrorLogFilePathTemplate, dir, constants.LogFilePath, date, service)

	PatchConvey("Test scheduleUpdateLogger", t, func() {
		updated := make(chan struct{})
		var sleepCount atomic.Int32

		control.done.Store(false)
		Mock(getCurrentDirectory).Return(dir, nil).Build()
		Mock(time.Now).Return(now).Build()
		Mock(time.Sleep).To(func(_ time.Duration) {
			if sleepCount.Add(1) == 1 {
				return
			}
			close(updated)
			runtime.Goexit()
		}).Build()

		control.scheduleUpdateLogger("svc")
		<-updated

		So(logFileHandler.Load(), ShouldNotBeNil)
		So(stdErrFileHandler.Load(), ShouldNotBeNil)
		_, logErr := os.Stat(logPath)
		So(logErr, ShouldBeNil)
		_, stderrErr := os.Stat(stderrPath)
		So(stderrErr, ShouldBeNil)
	})
}

func Test_parseLevel(t *testing.T) {
	Convey("Test parseLevel", t, func() {
		So(parseLevel("Debug"), ShouldEqual, zapcore.DebugLevel)
		So(parseLevel("DEBUG"), ShouldEqual, zapcore.DebugLevel)
		So(parseLevel("Info"), ShouldEqual, zapcore.InfoLevel)
		So(parseLevel("Info"), ShouldEqual, zapcore.InfoLevel)
		So(parseLevel(""), ShouldEqual, zapcore.InfoLevel)
	})
}

func Test_controlLoggerDebugf(t *testing.T) {
	Convey("Test controlLogger.debugf logs at debug level", t, func() {
		core, logs := observer.New(zapcore.DebugLevel)
		cl := &controlLogger{
			logger: &logger{zap.New(core)},
		}

		cl.debugf("hello %s", "world")

		entries := logs.All()
		So(entries, ShouldHaveLength, 1)
		So(entries[0].Level, ShouldEqual, zapcore.DebugLevel)
		So(entries[0].Message, ShouldEqual, "hello world")
	})
}
