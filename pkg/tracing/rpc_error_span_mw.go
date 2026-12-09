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

	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/cloudwego/kitex/pkg/endpoint"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"

	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
)

// 下面两个接口间接依赖 kitex_gen 生成的代码
type kitexResult interface {
	GetResult() any
}

type baseResponse interface {
	GetBase() *model.BaseResp
}

// RPCErrorSpanMiddleware 在 Kitex RPC 服务端返回后统一检查响应体里的 BaseResp.Code
func RPCErrorSpanMiddleware() endpoint.Middleware {
	return func(next endpoint.Endpoint) endpoint.Endpoint {
		return func(ctx context.Context, req, resp any) (err error) {
			err = next(ctx, req, resp)
			// RPC 错误直接透传
			if err != nil {
				return err
			}

			// 解析出 BaseResp
			baseResp := extractBaseResp(resp)
			if baseResp == nil {
				return nil
			}

			span := oteltrace.SpanFromContext(ctx)
			if !span.IsRecording() {
				return nil
			}

			// 记录成功 biz.code=0
			if isSuccessBizCode(baseResp.Code) {
				span.SetAttributes(attribute.Int64(constants.AttributeBizCode, 0))
				return nil
			}

			span.SetAttributes(attribute.Int64(constants.AttributeBizCode, baseResp.Code))
			// 对于服务端/下游依赖错误，将 span 标红
			if isServerSpanErrorCode(baseResp.Code) {
				span.SetStatus(codes.Error, baseResp.Msg)
			}
			return nil
		}
	}
}

func extractBaseResp(resp any) *model.BaseResp {
	if resp == nil {
		return nil
	}
	if r, ok := resp.(kitexResult); ok {
		resp = r.GetResult()
	}
	if br, ok := resp.(baseResponse); ok {
		return br.GetBase()
	}
	return nil
}

func isSuccessBizCode(code int64) bool {
	return code == errno.SuccessCode || code == errno.SuccessCodePaper || code == int64(consts.StatusOK)
}

func isServerSpanErrorCode(code int64) bool {
	// 标红：
	//   - 500xx 内部错误（含未显式包装的 fmt.Errorf/DB/Redis/RPC/教务网络错误兜底的 50001）
	//   - 40006（COS 上传交互失败）。
	// 不标红：
	//   - 200xx 参数错
	//   - 300xx 鉴权/Token 过期
	//   - 40001（含无开屏图等正常空态与参数校验）
	//   - 40002~40005 业务规则限制/不存在
	//   - 40007 教务 Cookie 过期
	//   - 40008 未评教。
	return code >= errno.InternalServiceErrorCode || code == errno.BizFileUploadErrorCode
}
