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

package rpc

import (
	"context"

	"github.com/west2-online/fzuhelper-server/kitex_gen/course"
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/base/client"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/logger"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
)

func InitCourseRPC() {
	c, err := client.InitCourseRPC()
	if err != nil {
		logger.Fatalf("api.rpc.course InitCourseRPC failed, err  %v", err)
	}
	courseClient = *c
}

func GetCourseListRPC(ctx context.Context, req *course.CourseListRequest) (*course.CourseListResponse, error) {
	resp, err := courseClient.GetCourseList(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("GetCourseListRPC: RPC called failed: %v", err.Error())
		return nil, errno.InternalServiceError.WithMessage(err.Error())
	}
	if err = utils.HandleBaseRespWithCookie(resp.Base); err != nil {
		return nil, err
	}

	return resp, nil
}

func GetCourseTermsListRPC(ctx context.Context, req *course.TermListRequest) (*course.TermListResponse, error) {
	resp, err := courseClient.GetTermList(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("GetTermListRPC: RPC called failed: %v", err.Error())
		return nil, errno.InternalServiceError.WithMessage(err.Error())
	}
	if err = utils.HandleBaseRespWithCookie(resp.Base); err != nil {
		return nil, err
	}
	return resp, nil
}

func GetCalendarRPC(ctx context.Context, req *course.GetCalendarRequest) ([]byte, error) {
	resp, err := courseClient.GetCalendar(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("GetCalendarRPC: RPC called failed: %v", err.Error())
		return nil, errno.InternalServiceError.WithMessage(err.Error())
	}
	if err = utils.HandleBaseRespWithCookie(resp.Base); err != nil {
		return nil, err
	}
	return resp.Ics, nil
}

func GetLocateDateRPC(ctx context.Context, req *course.GetLocateDateRequest) (*model.LocateDate, error) {
	resp, err := courseClient.GetLocateDate(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("GetLocateDateRPC: RPC called failed: %v", err.Error())
		return nil, errno.InternalServiceError.WithMessage(err.Error())
	}
	if !utils.IsSuccess(resp.Base) {
		return nil, errno.NewErrNo(resp.Base.Code, resp.Base.Msg)
	}
	return resp.LocateDate, nil
}

func GetFriendCourseRPC(ctx context.Context, req *course.GetFriendCourseRequest) (courses []*model.Course, err error) {
	resp, err := courseClient.GetFriendCourse(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("GetCourseListRPC: RPC called failed: %v", err.Error())
		return nil, errno.InternalServiceError.WithMessage(err.Error())
	}
	if err = utils.HandleBaseRespWithCookie(resp.Base); err != nil {
		return nil, errno.BizError.WithMessage("查看好友课表失败: " + resp.Base.Msg)
	}

	return resp.Data, nil
}

func GetAutoAdjustCourseListRPC(ctx context.Context, req *course.GetAutoAdjustCourseListRequest) (adjustCourses []*model.AdjustCourse, err error) {
	resp, err := courseClient.GetAutoAdjustCourseList(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("GetAutoAdjustCourseListRPC: RPC called failed: %v", err.Error())
		return nil, errno.InternalServiceError.WithMessage(err.Error())
	}
	if err = utils.HandleBaseRespWithCookie(resp.Base); err != nil {
		return nil, errno.BizError.WithMessage("获取自动调课列表失败: " + resp.Base.Msg)
	}

	return resp.Data, nil
}

func UpdateAutoAdjustCourseRPC(ctx context.Context, req *course.UpdateAdjustCourseRequest) (err error) {
	resp, err := courseClient.UpdateAdjustCourse(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("UpdateAutoAdjustCourseRPC: RPC called failed: %v", err.Error())
		return errno.InternalServiceError.WithMessage(err.Error())
	}
	if err = utils.HandleBaseRespWithCookie(resp.Base); err != nil {
		if resp.Base.Code == errno.InternalTimeoutErrorCode {
			return err
		}
		return errno.BizError.WithMessage("更新自动调课规则失败: " + resp.Base.Msg)
	}
	return nil
}

func UpsertCustomCourseRPC(ctx context.Context, req *course.UpsertCustomCourseRequest) (*course.UpsertCustomCourseResponse, error) {
	resp, err := courseClient.UpsertCustomCourse(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("UpsertCustomCourseRPC: RPC called failed: %v", err.Error())
		return nil, errno.InternalServiceError.WithMessage(err.Error())
	}
	if err = utils.HandleBaseRespWithCookie(resp.Base); err != nil {
		if resp.Base.Code == errno.InternalTimeoutErrorCode {
			return nil, err
		}
		return nil, errno.BizError.WithMessage("保存自定义课程失败: " + resp.Base.Msg)
	}
	return resp, nil
}

func DeleteCustomCourseRPC(ctx context.Context, req *course.DeleteCustomCourseRequest) error {
	resp, err := courseClient.DeleteCustomCourse(ctx, req)
	if err != nil {
		logger.WithCtx(ctx).Errorf("DeleteCustomCourseRPC: RPC called failed: %v", err.Error())
		return errno.InternalServiceError.WithMessage(err.Error())
	}
	if err = utils.HandleBaseRespWithCookie(resp.Base); err != nil {
		return errno.BizError.WithMessage("删除自定义课程失败: " + resp.Base.Msg)
	}
	return nil
}
