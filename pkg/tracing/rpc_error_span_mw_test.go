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

package tracing

import (
	"context"
	"testing"

	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/stretchr/testify/assert"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
)

type fakeRPCResp struct {
	Base *model.BaseResp
}

func (r *fakeRPCResp) GetBase() *model.BaseResp {
	return r.Base
}

type fakeKitexResult struct {
	Success *fakeRPCResp
}

func (r *fakeKitexResult) GetResult() any {
	return r.Success
}

func TestRPCErrorSpanMiddleware(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	defer func() { _ = tp.Shutdown(context.Background()) }()
	tracer := tp.Tracer("test")

	cases := []struct {
		name           string
		baseResp       *model.BaseResp
		wantBizCode    int64
		wantStatusCode codes.Code
	}{
		{
			name:           "standard success maps to 0 and stays unset",
			baseResp:       &model.BaseResp{Code: errno.SuccessCode, Msg: "ok"},
			wantBizCode:    0,
			wantStatusCode: codes.Unset,
		},
		{
			name:           "legacy 200 success maps to 0 and stays unset",
			baseResp:       &model.BaseResp{Code: int64(consts.StatusOK), Msg: "ok"},
			wantBizCode:    0,
			wantStatusCode: codes.Unset,
		},
		{
			name:           "client warning records biz.code without marking span error",
			baseResp:       &model.BaseResp{Code: errno.BizJwchEvaluationNotFoundCode, Msg: "un-evaluated"},
			wantBizCode:    errno.BizJwchEvaluationNotFoundCode,
			wantStatusCode: codes.Unset,
		},
		{
			name:           "internal error marks span error",
			baseResp:       &model.BaseResp{Code: errno.InternalServiceErrorCode, Msg: "internal error"},
			wantBizCode:    errno.InternalServiceErrorCode,
			wantStatusCode: codes.Error,
		},
		{
			name:           "jwch cookie error records biz.code without marking span error",
			baseResp:       &model.BaseResp{Code: errno.BizJwchCookieExceptionCode, Msg: "session expired"},
			wantBizCode:    errno.BizJwchCookieExceptionCode,
			wantStatusCode: codes.Unset,
		},
		{
			name:           "file upload error marks span error",
			baseResp:       &model.BaseResp{Code: errno.BizFileUploadErrorCode, Msg: "cos upload failed"},
			wantBizCode:    errno.BizFileUploadErrorCode,
			wantStatusCode: codes.Error,
		},
	}

	mw := RPCErrorSpanMiddleware()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exporter.Reset()
			ctx, span := tracer.Start(context.Background(), "course.CourseService/GetCourseList")
			res := &fakeKitexResult{}

			ep := mw(func(_ context.Context, _, resp any) error {
				if r, ok := resp.(*fakeKitexResult); ok {
					r.Success = &fakeRPCResp{Base: tc.baseResp}
				}
				return nil
			})

			err := ep(ctx, nil, res)
			assert.NoError(t, err)
			span.End()

			spans := exporter.GetSpans()
			if assert.Len(t, spans, 1) {
				assert.Contains(t, spans[0].Attributes, attribute.Int64(constants.AttributeBizCode, tc.wantBizCode))
				assert.Equal(t, tc.wantStatusCode, spans[0].Status.Code)
			}
		})
	}
}
