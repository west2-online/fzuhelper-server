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
	"math"

	"github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
)

func (s *UserService) SubmitAccountDeletion(stuID string) (*model.AccountDeletionRequest, error) {
	if stuID == "" {
		return nil, errno.AuthMissing
	}
	return s.db.User.SubmitAccountDeletion(s.ctx, stuID)
}

func (s *UserService) CancelAccountDeletionOnLogin(stuID string) error {
	if stuID == "" {
		return errno.AuthMissing
	}
	return s.db.User.CancelAccountDeletionOnLogin(s.ctx, stuID)
}

func (s *UserService) CompleteAccountDeletion(secret string, id int64) error {
	if !utils.CheckPwd(secret) {
		return errno.AuthInvalid
	}
	if id <= 0 {
		return errno.ParamError.WithMessage("申请 ID 必须为正整数")
	}
	return s.db.User.CompleteAccountDeletion(s.ctx, id)
}

func (s *UserService) ListAccountDeletionRequests(secret, status string, page, size int64) ([]model.AccountDeletionRequest, int64, error) {
	if !utils.CheckPwd(secret) {
		return nil, 0, errno.AuthInvalid
	}
	switch status {
	case "", model.DeletionPending, model.DeletionCancelled, model.DeletionCompleted:
	default:
		return nil, 0, errno.ParamError.WithMessage("无效的注销申请状态")
	}
	const defaultSize, maxSize = 20, 100
	if page <= 0 {
		page = 1
	}
	if size <= 0 {
		size = defaultSize
	}
	size = min(size, maxSize)
	if page-1 > math.MaxInt/size {
		return nil, 0, errno.ParamError.WithMessage("页码过大")
	}
	return s.db.User.ListAccountDeletionRequests(s.ctx, status, int((page-1)*size), int(size))
}
