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
	"fmt"
	"time"

	"github.com/bytedance/sonic"

	"github.com/west2-online/fzuhelper-server/pkg/base/environment"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/db/model"
)

func (c *CacheUser) SetInvitationCodeCache(ctx context.Context, key string, code string) error {
	if environment.IsTestEnvironment() {
		return nil
	}
	value := fmt.Sprintf("%s-%d", code, time.Now().Unix())
	if err := c.client.Set(ctx, key, value, constants.UserInvitationCodeKeyExpire).Err(); err != nil {
		return fmt.Errorf("dal.SetInvitationCodeCache: Set cache failed: %w", err)
	}
	return nil
}

func (c *CacheUser) SetCodeStuIdMappingCache(ctx context.Context, key, stuId string) error {
	if environment.IsTestEnvironment() {
		return nil
	}
	if err := c.client.Set(ctx, key, stuId, constants.UserInvitationCodeKeyExpire).Err(); err != nil {
		return fmt.Errorf("dal.SetCodeStuIdMappingCache: Set cache failed: %w", err)
	}
	return nil
}

func (c *CacheUser) RemoveCodeStuIdMappingCache(ctx context.Context, key string) error {
	if environment.IsTestEnvironment() {
		return nil
	}
	if err := c.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("dal.RemoveCodeStuIdMappingCache: Delete cache failed: %w", err)
	}
	return nil
}

func (c *CacheUser) RemoveInvitationCodeCache(ctx context.Context, key string) error {
	if environment.IsTestEnvironment() {
		return nil
	}
	if err := c.client.Del(ctx, key).Err(); err != nil {
		return fmt.Errorf("dal.RemoveInvitationCodeCache: Delete cache failed: %w", err)
	}
	return nil
}

func (c *CacheUser) InvalidateFriendListCache(ctx context.Context, stuId string) error {
	if environment.IsTestEnvironment() {
		return nil
	}
	userFriendKey := fmt.Sprintf("user_friends:%v", stuId)
	if err := c.client.Del(ctx, userFriendKey).Err(); err != nil {
		return fmt.Errorf("dal.InvalidateFriendListCache: Delete cache failed: %w", err)
	}
	return nil
}

func (c *CacheUser) SetUserFriendListCache(ctx context.Context, stuId string, friendList []*model.UserFriend) error {
	if environment.IsTestEnvironment() {
		return nil
	}
	pipe := c.client.Pipeline()
	userFriendKey := fmt.Sprintf("user_friends:%v", stuId)
	// Delete old key first
	pipe.Del(ctx, userFriendKey)
	// Then set new friend list
	for _, friend := range friendList {
		val, err := sonic.Marshal(userFriendCacheValue{
			OrderSeq:  friend.OrderSeq,
			CreatedAt: friend.CreatedAt.Unix(),
		})
		if err != nil {
			return fmt.Errorf("dal.SetUserFriendListCache: marshal failed for %s: %w", friend.FriendId, err)
		}
		pipe.HSet(ctx, userFriendKey, friend.FriendId, val)
	}
	pipe.Expire(ctx, userFriendKey, constants.UserFriendKeyExpire)
	_, err := pipe.Exec(ctx)
	if err != nil {
		return fmt.Errorf("dal.SetUserFriendListCache: Set cache failed: %w", err)
	}
	return nil
}
