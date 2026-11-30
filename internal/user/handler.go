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

package user

import (
	"context"

	"github.com/west2-online/fzuhelper-server/internal/user/pack"
	"github.com/west2-online/fzuhelper-server/internal/user/service"
	"github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/kitex_gen/user"
	"github.com/west2-online/fzuhelper-server/pkg/base"
	metainfoContext "github.com/west2-online/fzuhelper-server/pkg/base/context"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	db "github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/singleflight"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
)

// UserServiceImpl implements the last service interface defined in the IDL.
type UserServiceImpl struct {
	ClientSet *base.ClientSet
	taskQueue taskqueue.TaskQueue
}

func NewUserService(clientSet *base.ClientSet, taskQueue taskqueue.TaskQueue) *UserServiceImpl {
	return &UserServiceImpl{
		ClientSet: clientSet,
		taskQueue: taskQueue,
	}
}

// GetLoginData implements the UserServiceImpl interface.
func (s *UserServiceImpl) GetLoginData(ctx context.Context, req *user.GetLoginDataRequest) (resp *user.GetLoginDataResponse, err error) {
	resp = new(user.GetLoginDataResponse)
	l := service.NewUserService(ctx, "", nil, s.ClientSet, s.taskQueue)
	id, cookies, err := l.GetLoginData(req)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Id = id
	resp.Cookies = cookies
	return resp, err
}

// GetUserInfo implements the UserServiceImpl interface.
func (s *UserServiceImpl) GetUserInfo(ctx context.Context, request *user.GetUserInfoRequest) (resp *user.GetUserInfoResponse, err error) {
	resp = new(user.GetUserInfoResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	isGraduate := utils.IsGraduate(loginData.Id)
	key := singleflight.Key(constants.SingleflightUserInfoPrefix, stuId, isGraduate)

	info, err := singleflight.Do(key, func() (*db.Student, error) {
		l := service.NewUserService(ctx, loginData.Id, utils.ParseCookies(loginData.Cookies), s.ClientSet, s.taskQueue)
		if isGraduate {
			return l.GetUserInfoYjsy(metainfoContext.ExtractIDFromLoginData(loginData))
		}
		return l.GetUserInfo(metainfoContext.ExtractIDFromLoginData(loginData))
	})
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Data = pack.BuildInfoResp(info)
	return resp, nil
}

// GetGetLoginDataForYJSY implements the UserServiceImpl interface.
func (s *UserServiceImpl) GetGetLoginDataForYJSY(ctx context.Context, req *user.GetLoginDataForYJSYRequest) (
	resp *user.GetLoginDataForYJSYResponse, err error,
) {
	resp = new(user.GetLoginDataForYJSYResponse)
	l := service.NewUserService(ctx, "", nil, s.ClientSet, s.taskQueue)
	cookies, err := l.GetLoginDataForYJSY(req)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Id = utils.MarkGraduate(req.Id) // yjsy的访问不需要id，5个前导0+学号表示研究生标识
	resp.Cookies = cookies
	return resp, err
}

// GetInvitationCode implements the UserServiceImpl interface.
func (s *UserServiceImpl) GetInvitationCode(ctx context.Context, request *user.GetInvitationCodeRequest) (
	resp *user.GetInvitationCodeResponse, err error,
) {
	resp = new(user.GetInvitationCodeResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	l := service.NewUserService(ctx, loginData.Id, utils.ParseCookies(loginData.Cookies), s.ClientSet, s.taskQueue)
	code, expireAt, err := l.GetInvitationCode(metainfoContext.ExtractIDFromLoginData(loginData), request.GetIsRefresh())
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.InvitationCode = code
	resp.ExpireAt = expireAt
	return resp, err
}

// BindInvitation implements the UserServiceImpl interface.
func (s *UserServiceImpl) BindInvitation(ctx context.Context, request *user.BindInvitationRequest) (
	resp *user.BindInvitationResponse, err error,
) {
	resp = new(user.BindInvitationResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	l := service.NewUserService(ctx, loginData.Id, utils.ParseCookies(loginData.Cookies), s.ClientSet, s.taskQueue)
	err = l.BindInvitation(metainfoContext.ExtractIDFromLoginData(loginData), request.InvitationCode)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	return resp, err
}

// GetFriendList implements the UserServiceImpl interface.
func (s *UserServiceImpl) GetFriendList(ctx context.Context, request *user.GetFriendListRequest) (
	resp *user.GetFriendListResponse, err error,
) {
	resp = new(user.GetFriendListResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	stuId := metainfoContext.ExtractIDFromLoginData(loginData)
	key := singleflight.Key(constants.SingleflightFriendListPrefix, stuId)

	data, err := singleflight.Do(key, func() ([]*model.UserFriendInfo, error) {
		l := service.NewUserService(ctx, loginData.Id, utils.ParseCookies(loginData.Cookies), s.ClientSet, s.taskQueue)
		return l.GetFriendList(stuId)
	})
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Data = data
	resp.Base = base.BuildSuccessResp()
	return resp, err
}

// DeleteFriend implements the UserServiceImpl interface.
func (s *UserServiceImpl) DeleteFriend(ctx context.Context, request *user.DeleteFriendRequest) (
	resp *user.DeleteFriendResponse, err error,
) {
	resp = new(user.DeleteFriendResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	l := service.NewUserService(ctx, loginData.Id, utils.ParseCookies(loginData.Cookies), s.ClientSet, s.taskQueue)
	err = l.DeleteUserFriend(loginData, request.Id)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	return resp, err
}

func (s *UserServiceImpl) VerifyFriend(ctx context.Context, request *user.VerifyFriendRequest) (
	resp *user.VerifyFriendResponse, err error,
) {
	resp = new(user.VerifyFriendResponse)
	res, err := service.NewUserService(ctx, "", nil, s.ClientSet, s.taskQueue).VerifyUserFriend(request.Id, request.FriendId)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.FriendExist = res
	resp.Base = base.BuildSuccessResp()
	return resp, err
}

func (s *UserServiceImpl) CancelInvite(ctx context.Context, request *user.CancelInviteRequest) (
	resp *user.CancelInviteResponse, err error,
) {
	resp = new(user.CancelInviteResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	l := service.NewUserService(ctx, loginData.Id, utils.ParseCookies(loginData.Cookies), s.ClientSet, s.taskQueue)
	err = l.CancelInvitationCode(loginData)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	return resp, err
}

// GetFriendMaxNum implements the UserServiceImpl interface.
func (s *UserServiceImpl) GetFriendMaxNum(ctx context.Context, request *user.GetFriendMaxNumRequest) (
	resp *user.GetFriendMaxNumResponse, err error,
) {
	resp = new(user.GetFriendMaxNumResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	l := service.NewUserService(ctx, loginData.Id, utils.ParseCookies(loginData.Cookies), s.ClientSet, s.taskQueue)
	maxNum := l.GetFriendMaxNum(metainfoContext.ExtractIDFromLoginData(loginData))
	resp.Data = &model.FriendMaxNumInfo{MaxNum: maxNum}
	resp.Base = base.BuildSuccessResp()
	return resp, nil
}

// ReorderFriendList implements the UserServiceImpl interface.
func (s *UserServiceImpl) ReorderFriendList(ctx context.Context, request *user.ReorderFriendListRequest) (
	resp *user.ReorderFriendListResponse, err error,
) {
	resp = new(user.ReorderFriendListResponse)
	loginData, err := metainfoContext.GetLoginData(ctx)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	l := service.NewUserService(ctx, loginData.Id, utils.ParseCookies(loginData.Cookies), s.ClientSet, s.taskQueue)
	err = l.ReorderFriendList(metainfoContext.ExtractIDFromLoginData(loginData), request.FriendIds)
	if err != nil {
		resp.Base = base.BuildBaseResp(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	return resp, nil
}

// SubmitAccountDeletion implements the UserServiceImpl interface.
func (s *UserServiceImpl) SubmitAccountDeletion(ctx context.Context, request *user.SubmitAccountDeletionRequest) (
	resp *user.SubmitAccountDeletionResponse, err error,
) {
	resp = new(user.SubmitAccountDeletionResponse)
	l := service.NewUserService(ctx, "", nil, s.ClientSet, s.taskQueue)
	record, err := l.SubmitAccountDeletion()
	if err != nil {
		resp.Base = base.BuildRespAndLog(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Record = pack.BuildAccountDeletionRecord(record)
	return resp, nil
}

// CancelAccountDeletionOnLogin implements the UserServiceImpl interface.
func (s *UserServiceImpl) CancelAccountDeletionOnLogin(ctx context.Context, request *user.CancelAccountDeletionOnLoginRequest) (
	resp *user.AccountDeletionActionResponse, err error,
) {
	resp = new(user.AccountDeletionActionResponse)
	l := service.NewUserService(ctx, "", nil, s.ClientSet, s.taskQueue)
	err = l.CancelAccountDeletionOnLogin()
	if err != nil {
		resp.Base = base.BuildRespAndLog(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	return resp, nil
}

// CompleteAccountDeletion implements the UserServiceImpl interface.
func (s *UserServiceImpl) CompleteAccountDeletion(ctx context.Context, request *user.CompleteAccountDeletionRequest) (
	resp *user.AccountDeletionActionResponse, err error,
) {
	resp = new(user.AccountDeletionActionResponse)
	l := service.NewUserService(ctx, "", nil, s.ClientSet, s.taskQueue)
	err = l.CompleteAccountDeletion(request.Secret, request.Id)
	if err != nil {
		resp.Base = base.BuildRespAndLog(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	return resp, nil
}

// ListAccountDeletionRequests implements the UserServiceImpl interface.
func (s *UserServiceImpl) ListAccountDeletionRequests(ctx context.Context, request *user.ListAccountDeletionRequestsRequest) (
	resp *user.ListAccountDeletionRequestsResponse, err error,
) {
	resp = new(user.ListAccountDeletionRequestsResponse)
	l := service.NewUserService(ctx, "", nil, s.ClientSet, s.taskQueue)
	records, total, err := l.ListAccountDeletionRequests(request.Secret, request.GetStatus(), request.GetPageNum(), request.GetPageSize())
	if err != nil {
		resp.Base = base.BuildRespAndLog(err)
		return resp, nil
	}
	resp.Base = base.BuildSuccessResp()
	resp.Items = pack.BuildAccountDeletionRecords(records)
	resp.Total = total
	return resp, nil
}
