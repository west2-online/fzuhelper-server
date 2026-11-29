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
	"errors"

	"gorm.io/gorm"

	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/errno"
)

func (c *DBUser) SubmitAccountDeletion(ctx context.Context, stuID string) (*model.AccountDeletionRequest, error) {
	var record model.AccountDeletionRequest
	err := c.client.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// The unique pending row stays locked until its receipt has been read.
		err := tx.Exec(`INSERT INTO `+constants.AccountDeletionTableName+`
            (stu_id, first_submitted_at, last_submitted_at)
            VALUES (?, UTC_TIMESTAMP(3), UTC_TIMESTAMP(3))
            ON DUPLICATE KEY UPDATE last_submitted_at = GREATEST(last_submitted_at, UTC_TIMESTAMP(3))`, stuID).Error
		if err != nil {
			return err
		}
		return tx.Table(constants.AccountDeletionTableName).
			Where("stu_id = ? AND pending_flag = 1", stuID).Take(&record).Error
	})
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (c *DBUser) CancelAccountDeletionOnLogin(ctx context.Context, stuID string) error {
	return c.client.WithContext(ctx).Table(constants.AccountDeletionTableName).
		Where("stu_id = ? AND pending_flag = 1", stuID).
		Where("last_submitted_at <= UTC_TIMESTAMP(3) AND cooldown_ends_at > UTC_TIMESTAMP(3)").
		Updates(map[string]any{"status": model.DeletionCancelled, "resolved_at": gorm.Expr("UTC_TIMESTAMP(3)")}).Error
}

func (c *DBUser) CompleteAccountDeletion(ctx context.Context, id int64) error {
	return c.client.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Table(constants.AccountDeletionTableName).
			Where("id = ? AND status = ? AND cooldown_ends_at <= UTC_TIMESTAMP(3)", id, model.DeletionPending).
			Updates(map[string]any{"status": model.DeletionCompleted, "resolved_at": gorm.Expr("UTC_TIMESTAMP(3)")})
		if result.Error != nil || result.RowsAffected == 1 {
			return result.Error
		}

		var record model.AccountDeletionRequest
		err := tx.Table(constants.AccountDeletionTableName).Select("status").Where("id = ?", id).Take(&record).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errno.NewErrNo(errno.BizNotExist, "注销申请不存在")
		}
		if err != nil {
			return err
		}
		switch record.Status {
		case model.DeletionCompleted:
			return nil
		case model.DeletionCancelled:
			return errno.NewErrNo(errno.BizLogicCode, "注销申请已撤销")
		default:
			return errno.NewErrNo(errno.BizLimitCode, "注销申请尚在七天冷静期内")
		}
	})
}

func (c *DBUser) ListAccountDeletionRequests(ctx context.Context, status string, offset, limit int) ([]model.AccountDeletionRequest, int64, error) {
	var records []model.AccountDeletionRequest
	var total int64
	err := c.client.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		query := tx.Table(constants.AccountDeletionTableName)
		if status != "" {
			query = query.Where("status = ?", status)
		}
		if err := query.Count(&total).Error; err != nil {
			return err
		}
		return query.Order("last_submitted_at DESC, id DESC").Limit(limit).Offset(offset).Find(&records).Error
	})
	return records, total, err
}
