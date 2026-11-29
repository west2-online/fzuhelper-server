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

package service

import (
	"fmt"
	"slices"

	"github.com/bytedance/sonic"

	"github.com/west2-online/fzuhelper-server/internal/course/pack"
	"github.com/west2-online/fzuhelper-server/kitex_gen/course"
	loginmodel "github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/kitex_gen/user"
	"github.com/west2-online/fzuhelper-server/pkg/base/context"
	metainfoContext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
	"github.com/west2-online/jwch"
)

func (s *CourseService) GetFriendCourse(req *course.GetFriendCourseRequest) ([]*loginmodel.Course, error) {
	loginData, err := metainfoContext.GetLoginData(s.ctx)
	if err != nil {
		return nil, errno.ErrNoWithPreMessage(err, "Course.GetFriendCourse: Get login data failed")
	}
	stuId := context.ExtractIDFromLoginData(loginData)
	// 验证好友
	resp, err := s.userClient.VerifyFriend(s.ctx, &user.VerifyFriendRequest{Id: stuId, FriendId: req.Id})
	if err != nil {
		return nil, errno.Errorf(errno.InternalRPCErrorCode, "Course.GetFriendCourse: Verify friend rpc failed: %v", err)
	}
	if err = utils.HandleBaseRespToErrno(resp.Base); err != nil {
		return nil, errno.ErrNoWithPreMessage(err, "Course.GetFriendCourse: Verify friend failed")
	}
	if !resp.FriendExist {
		return nil, errno.NewErrNo(errno.ParamRangeCode, "Course.GetFriendCourse: 只能查看好友的课表")
	}
	termKey := fmt.Sprintf("terms:%s", req.Id)
	/* 这里如果terms Cache没命中 无法验证term的合法性 也就会拒绝返回好友课表
	   而term也是会在学生刷新课表时缓存 并且term似乎目前并不在db内存储
	   此外因为jwch与yjsy的区别 term也有两个结构 这边就直接用string来处理了
	*/
	var terms []string
	if s.cache.IsKeyExist(s.ctx, termKey) {
		termsList, err := s.cache.Course.GetTermsCache(s.ctx, termKey)
		if err != nil {
			return nil, errno.ErrNoWithPreMessage(err, "Course.GetFriendCourse: Get term failed")
		}
		terms = termsList
	} else {
		dbTerms, err := s.db.Course.GetUserTermByStuId(s.ctx, req.Id)
		if err != nil {
			return nil, errno.ErrNoWithPreMessage(err, "Course.GetFriendCourse: Get term from database failed")
		}
		if dbTerms != nil {
			terms = pack.ParseTerm(dbTerms.TermTime)
		}
	}
	// 查不到 term
	if terms == nil {
		return nil, errno.NewErrNo(errno.ParamRangeCode, "Course.GetFriendCourse: Friend termList empty")
	}
	/*
		由于本科生查课表时正确传参是202501、研究生则是2024-2025-1
		为防止因此导致term无效。下面做了一个映射的操作
	*/
	var reqTerm string
	switch {
	case slices.Contains(terms, req.Term):
		reqTerm = req.Term
	case utils.IsYjsyTerm(req.Term):
		if !slices.Contains(terms, utils.MapYjsyTerm(req.Term)) {
			return nil, errno.NewErrNo(errno.InternalServiceErrorCode, "Course.GetFriendCourse: Invalid term")
		}
		reqTerm = utils.MapYjsyTerm(req.Term)
	case utils.IsJwchTerm(req.Term):
		if !slices.Contains(terms, utils.MapJwchTerm(req.Term)) {
			return nil, errno.NewErrNo(errno.InternalServiceErrorCode, "Course.GetFriendCourse: Invalid term")
		}
		reqTerm = utils.MapJwchTerm(req.Term)
	default:
		return nil, errno.NewErrNo(errno.InternalServiceErrorCode, "Course.GetFriendCourse: Invalid term")
	}
	if !slices.Contains(pack.GetTop2TermLists(terms), reqTerm) {
		return nil, errno.NewErrNo(errno.ParamRangeCode, "Course.GetFriendCourse: 只能查看好友最近两个学期的课表")
	}
	/* cache 返回的两个course结构有区别 而目前判别研究生身份的方法需要loginData.Id
	在cache命中的情况下 先后两次尝试获取并返回课表
	*/
	courseKey := fmt.Sprintf("course:%s:%s", req.Id, reqTerm)
	if s.cache.IsKeyExist(s.ctx, courseKey) {
		courses, err := s.cache.Course.GetCoursesCache(s.ctx, courseKey)
		if err != nil {
			return nil, errno.ErrNoWithPreMessage(err, "Course.GetFriendCourse: Get courses failed")
		}
		if courses != nil {
			return s.removeDuplicateCourses(pack.BuildCourse(courses)), nil
		}
		// cache 命中却没有course数据 做出查找研究生课表的尝试
		yjsyCourses, err := s.cache.Course.GetCoursesCacheYjsy(s.ctx, courseKey)
		if err != nil {
			return nil, errno.ErrNoWithPreMessage(err, "Course.GetFriendCourse: Get courses failed")
		}
		return pack.BuildCourseYjsy(yjsyCourses), nil
	}

	var courses *model.UserCourse
	courses, err = s.db.Course.GetUserTermCourseByStuIdAndTerm(s.ctx, req.Id, reqTerm)
	if err != nil {
		return nil, errno.ErrNoWithPreMessage(err, "Course.GetFriendCourse: Get courses failed")
	}
	if courses == nil {
		return nil, errno.NewErrNo(errno.BizNotExist, "Course.GetFriendCourse: 暂无好友课表信息，快通知好友登录App刷新课表吧")
	}
	list := make([]*loginmodel.Course, 0)
	if courses.TermCourses != "" {
		if err = sonic.Unmarshal([]byte(courses.TermCourses), &list); err != nil {
			return nil, errno.Errorf(errno.InternalJSONErrorCode, "Course.GetFriendCourse: Unmarshal failed: %v", err)
		}
	}
	// 只处理本科生的调课信息
	if !utils.IsYjsyTerm(reqTerm) {
		adjustCourses, err := s.GetAutoAdjustCourseList(reqTerm)
		if err != nil {
			return nil, fmt.Errorf("service.GetFriendCourse: Get adjust course failed: %w", err)
		}
		for _, c := range list {
			jwchRules := pack.ToJwchScheduleRules(c.ScheduleRules)
			adjustRules := getAdjustRules(jwchRules, adjustCourses)
			c.ScheduleRules = pack.FromJwchScheduleRules(jwch.ApplyAdjustRules(jwchRules, adjustRules))
		}
	}
	return list, nil
}
