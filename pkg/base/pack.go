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

package base

import (
	"errors"
	"fmt"
	"time"

	"go.uber.org/zap"

	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/logger"
	jwchErrno "github.com/west2-online/jwch/errno"
	yjsyErrno "github.com/west2-online/yjsy/errno"
)

func BuildBaseResp(err error) *model.BaseResp {
	if err == nil {
		return &model.BaseResp{
			Code: errno.SuccessCode,
			Msg:  errno.Success.ErrorMsg,
		}
	}
	Errno := errno.ConvertErr(err)
	return &model.BaseResp{
		Code: Errno.ErrorCode,
		Msg:  Errno.ErrorMsg,
	}
}

func BuildSuccessResp() *model.BaseResp {
	return BuildBaseResp(nil) // 直接调用原始函数，传入 nil 表示无错误
}

func LogError(err error) {
	if err == nil {
		return
	}

	e := errno.ConvertErr(err)
	if e.StackTrace() != nil {
		logger.LError(err.Error(), zap.String(constants.StackTraceKey, fmt.Sprintf("%+v", e.StackTrace())))
		return
	}
	logger.LError(err.Error())
}

func BuildRespAndLog(err error) *model.BaseResp {
	if err == nil {
		return &model.BaseResp{
			Code: errno.SuccessCode,
			Msg:  errno.Success.ErrorMsg,
		}
	}

	Errno := errno.ConvertErr(err)
	if Errno.StackTrace() != nil {
		logger.LError(err.Error(), zap.String(constants.StackTraceKey, fmt.Sprintf("%+v", Errno.StackTrace())))
	} else {
		logger.LError(err.Error())
	}
	return &model.BaseResp{
		Code: Errno.ErrorCode,
		Msg:  Errno.ErrorMsg,
	}
}

// HandleJwchError 转换教务处的网络、超时、会话和评教错误
func HandleJwchError(err error) error {
	var jwchErr jwchErrno.ErrNo
	if errors.As(err, &jwchErr) {
		switch {
		case jwchErr.ErrorCode == jwchErrno.JwchTimeoutErrorCode:
			return errno.JwchTimeoutError
		case jwchErr.ErrorCode == jwchErrno.JwchNetworkErrorCode:
			return errno.InternalServiceError.WithMessage(err.Error())
		case errors.Is(jwchErr, jwchErrno.EvaluationNotFoundError):
			return errno.EvaluationNotFoundError
		case errors.Is(jwchErr, jwchErrno.CookieError):
			return errno.NewErrNo(errno.BizJwchCookieExceptionCode, jwchErr.ErrorMsg)
		}
	}
	if jwchErrno.IsTimeout(err) {
		return errno.JwchTimeoutError
	}
	return err
}

// HandleYjsyError 转换研究生院的请求、超时和会话错误
func HandleYjsyError(err error) error {
	var yjsyErr yjsyErrno.ErrNo
	if errors.As(err, &yjsyErr) {
		switch {
		case yjsyErr.ErrorCode == yjsyErrno.YjsyTimeoutErrorCode:
			hour := time.Now().In(constants.ChinaTZ).Hour()
			if hour >= 21 || hour < 6 {
				return errno.YjsyTimeoutError.WithMessage("当前时段暂时无法连接研究生管理系统，请在早6点后重试或使用网页版系统查询相关信息")
			}
			return errno.YjsyTimeoutError
		case yjsyErr.ErrorCode == yjsyErrno.HTTPQueryErrorCode:
			return errno.InternalServiceError.WithMessage(err.Error())
		case errors.Is(yjsyErr, yjsyErrno.CookieError):
			return errno.NewErrNo(errno.BizJwchCookieExceptionCode, yjsyErr.ErrorMsg)
		}
	}
	if yjsyErrno.IsTimeout(err) {
		return errno.YjsyTimeoutError
	}
	return err
}

func BuildTypeList[T any, U any](items []U, buildFunc func(U) T) []T {
	if len(items) == 0 {
		return nil
	}

	list := make([]T, len(items))
	for i, item := range items {
		list[i] = buildFunc(item)
	}
	return list
}
