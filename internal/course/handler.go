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

package course

import (
	"context"

	"github.com/west2-online/fzuhelper-server/internal/course/pack"
	"github.com/west2-online/fzuhelper-server/internal/course/service"
	"github.com/west2-online/fzuhelper-server/kitex_gen/course"
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/base"
	metainfoContext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/logger"
	"github.com/west2-online/fzuhelper-server/pkg/singleflight"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
)

// CourseServiceImpl implements the last service interface defined in the IDL.
type CourseServiceImpl struct {
	ClientSet *base.ClientSet
	taskQueue taskqueue.TaskQueue
}

func NewCourseService(clientSet *base.ClientSet, taskQueue taskqueue.TaskQueue) *CourseServiceImpl {
	return &CourseServiceImpl{
		ClientSet: clientSet,
		taskQueue: taskQueue,
	}
}

// GetCourseList implements the CourseServiceImpl interface.
func (s *CourseServiceImpl) GetCourseList(ctx context.Context, req *course.CourseListRequest) (resp *course.CourseListResponse, err error) {
	resp = new(course.CourseListResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(errno.ErrNoWithPreMessage(err, "Course.GetCourseList: Get login data failed"))
		return resp, nil
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	isGraduate := utils.IsGraduate(loginData.Id)
	isRefresh := req.IsRefresh != nil && *req.IsRefresh
	key := singleflight.Key(constants.SingleflightCourseListPrefix, stuId, req.Term, isGraduate, isRefresh)

	res, err := singleflight.Do(key, func() ([]*model.Course, error) {
		svc := service.NewCourseService(ctx, s.ClientSet, s.taskQueue)
		if isGraduate {
			return svc.GetCourseListYjsy(req, loginData)
		} else {
			// 检查学期是否合法的逻辑在 service 里面实现了，这里不需要再检查
			// 原因：GetSemesterCourses() 要用到 jwch 里面的 GetTerms() 函数返回的 ViewState 和 EventValidation 参数，顺便检查可以减少请求次数
			return svc.GetCourseList(req, loginData)
		}
	})
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		logger.WithCtx(ctx).Errorf("Course.GetCourseList: GetCourseList failed: %v", err)
		return resp, nil
	}
	resp.Data = res

	customCourses, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).GetCustomCourses(ctx, stuId, req.Term)
	if err != nil {
		logger.WithCtx(ctx).Errorf("Course.GetCourseList: GetCustomCourses failed: %v", err)
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.CustomCourses = customCourses

	return resp, nil
}

func (s *CourseServiceImpl) UpsertCustomCourse(ctx context.Context, req *course.UpsertCustomCourseRequest) (
	resp *course.UpsertCustomCourseResponse, err error,
) {
	resp = new(course.UpsertCustomCourseResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(errno.ErrNoWithPreMessage(err, "Course.UpsertCustomCourse: Get login data failed"))
		return resp, nil
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	courseID, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).UpsertCustomCourse(ctx, stuId, loginData, req)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.CourseId = &courseID
	return resp, nil
}

func (s *CourseServiceImpl) DeleteCustomCourse(ctx context.Context, req *course.DeleteCustomCourseRequest) (
	resp *course.DeleteCustomCourseResponse, err error,
) {
	resp = new(course.DeleteCustomCourseResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(errno.ErrNoWithPreMessage(err, "Course.DeleteCustomCourse: Get login data failed"))
		return resp, nil
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	err = service.NewCourseService(ctx, s.ClientSet, s.taskQueue).DeleteCustomCourse(ctx, stuId, req)
	resp.Base = base.BuildBaseResp(err)
	return resp, nil
}

func (s *CourseServiceImpl) GetTermList(ctx context.Context, req *course.TermListRequest) (resp *course.TermListResponse, err error) {
	resp = new(course.TermListResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(errno.ErrNoWithPreMessage(err, "Course.GetTermList: Get login data failed"))
		return resp, nil
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	isGraduate := utils.IsGraduate(loginData.Id)
	key := singleflight.Key(constants.SingleflightCourseTermsPrefix, stuId, isGraduate)

	res, err := singleflight.Do(key, func() ([]string, error) {
		svc := service.NewCourseService(ctx, s.ClientSet, s.taskQueue)
		if isGraduate {
			return svc.GetTermsListYjsy(loginData)
		} else {
			return svc.GetTermsList(loginData)
		}
	})
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Data = res
	return resp, nil
}

func (s *CourseServiceImpl) GetCalendar(ctx context.Context, req *course.GetCalendarRequest) (resp *course.GetCalendarResponse, err error) {
	resp = new(course.GetCalendarResponse)
	res, err := service.NewCourseService(ctx, s.ClientSet, nil).GetCalendar(req.StuId)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Ics = res
	return resp, nil
}

func (s *CourseServiceImpl) GetLocateDate(ctx context.Context, _ *course.GetLocateDateRequest) (resp *course.GetLocateDateResponse, err error) {
	resp = new(course.GetLocateDateResponse)
	res, err := service.NewCourseService(ctx, s.ClientSet, nil).GetLocateDate()
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.LocateDate = res
	return resp, nil
}

func (s *CourseServiceImpl) GetFriendCourse(ctx context.Context, req *course.GetFriendCourseRequest) (
	resp *course.GetFriendCourseResponse, err error,
) {
	resp = new(course.GetFriendCourseResponse)
	res, err := service.NewCourseService(ctx, s.ClientSet, nil).GetFriendCourse(req)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Data = res
	return resp, nil
}

func (s *CourseServiceImpl) GetAutoAdjustCourseList(ctx context.Context, req *course.GetAutoAdjustCourseListRequest) (
	resp *course.GetAutoAdjustCourseListResponse, err error,
) {
	resp = new(course.GetAutoAdjustCourseListResponse)
	list, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).GetAutoAdjustCourseList(req.Term)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Data = pack.BuildAdjustCourseList(list)
	return resp, nil
}

func (s *CourseServiceImpl) UpdateAdjustCourse(ctx context.Context, req *course.UpdateAdjustCourseRequest) (
	resp *course.UpdateAdjustCourseResponse, err error,
) {
	resp = new(course.UpdateAdjustCourseResponse)
	err = service.NewCourseService(ctx, s.ClientSet, s.taskQueue).UpdateAutoAdjustCourse(req)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	return resp, nil
}

func (s *CourseServiceImpl) CreateAdjustCourse(ctx context.Context, req *course.CreateAdjustCourseRequest) (
	resp *course.CreateAdjustCourseResponse, err error,
) {
	resp = new(course.CreateAdjustCourseResponse)

	created, err := service.NewCourseService(ctx, s.ClientSet, s.taskQueue).CreateAutoAdjustCourse(req)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Created = &created
	return resp, nil
}
