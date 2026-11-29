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

package common

import (
	"context"
	"fmt"

	"github.com/west2-online/fzuhelper-server/internal/common/pack"
	"github.com/west2-online/fzuhelper-server/internal/common/service"
	"github.com/west2-online/fzuhelper-server/kitex_gen/common"
	kitexmodel "github.com/west2-online/fzuhelper-server/kitex_gen/model"
	"github.com/west2-online/fzuhelper-server/pkg/base"
	"github.com/west2-online/fzuhelper-server/pkg/constants"
	"github.com/west2-online/fzuhelper-server/pkg/db/model"
	"github.com/west2-online/fzuhelper-server/pkg/db/toolbox"
	"github.com/west2-online/fzuhelper-server/pkg/logger"
	"github.com/west2-online/fzuhelper-server/pkg/singleflight"
	"github.com/west2-online/fzuhelper-server/pkg/taskqueue"
	"github.com/west2-online/fzuhelper-server/pkg/utils"
	"github.com/west2-online/jwch"
)

type noticeResult struct {
	list  []model.Notice
	total int
}

// CommonServiceImpl implements the last service interface defined in the IDL.
type CommonServiceImpl struct {
	ClientSet *base.ClientSet
	taskQueue taskqueue.TaskQueue
}

func NewCommonService(clientSet *base.ClientSet, taskQueue taskqueue.TaskQueue) *CommonServiceImpl {
	return &CommonServiceImpl{
		ClientSet: clientSet,
		taskQueue: taskQueue,
	}
}

// GetCSS implements the CommonServiceImpl interface.
func (s *CommonServiceImpl) GetCSS(ctx context.Context, req *common.GetCSSRequest) (resp *common.GetCSSResponse, err error) {
	resp = new(common.GetCSSResponse)
	css, err := service.NewCommonService(ctx, s.ClientSet, nil).GetCSS()
	if err != nil {
		resp.Css = fmt.Append(nil, err)
		return resp, nil
	}
	resp.Css = *css
	return resp, nil
}

// GetHtml implements the CommonServiceImpl interface.
func (s *CommonServiceImpl) GetHtml(ctx context.Context, req *common.GetHtmlRequest) (resp *common.GetHtmlResponse, err error) {
	resp = new(common.GetHtmlResponse)
	html, err := service.NewCommonService(ctx, s.ClientSet, nil).GetHtml()
	if err != nil {
		resp.Html = fmt.Append(nil, err)
		return resp, nil
	}
	resp.Html = *html
	return resp, nil
}

// GetUserAgreement implements the CommonServiceImpl interface.
func (s *CommonServiceImpl) GetUserAgreement(ctx context.Context,
	req *common.GetUserAgreementRequest,
) (resp *common.GetUserAgreementResponse, err error) {
	resp = new(common.GetUserAgreementResponse)
	agreement, err := service.NewCommonService(ctx, s.ClientSet, nil).GetUserAgreement()
	if err != nil {
		resp.UserAgreement = fmt.Append(nil, err)
		return resp, nil
	}
	resp.UserAgreement = *agreement
	return resp, nil
}

// GetTermsList implements the CommonServiceImpl interface.
func (s *CommonServiceImpl) GetTermsList(ctx context.Context, req *common.TermListRequest) (resp *common.TermListResponse, err error) {
	resp = new(common.TermListResponse)

	termList, err := singleflight.Do(constants.SingleflightTermListKey, func() (*jwch.SchoolCalendar, error) {
		return service.NewCommonService(ctx, s.ClientSet, s.taskQueue).GetTermList()
	})
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.TermLists = pack.BuildTermsList(termList)
	return resp, nil
}

// GetTerm implements the CommonServiceImpl interface.
func (s *CommonServiceImpl) GetTerm(ctx context.Context, req *common.TermRequest) (resp *common.TermResponse, err error) {
	resp = new(common.TermResponse)

	// 研究生端(yjsy)传 "2026-2027-1" 格式，统一映射为 jwch 的 "202601" 格式
	if utils.IsYjsyTerm(req.Term) {
		req.Term = utils.MapYjsyTerm(req.Term)
	}

	key := singleflight.Key(constants.SingleflightTermPrefix, req.Term)
	term, err := singleflight.Do(key, func() (*jwch.CalTermEvents, error) {
		return service.NewCommonService(ctx, s.ClientSet, s.taskQueue).GetTerm(req)
	})
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.TermInfo = pack.BuildTermInfo(term)
	return resp, nil
}

func (s *CommonServiceImpl) GetNotices(ctx context.Context, req *common.NoticeRequest) (resp *common.NoticeResponse, err error) {
	resp = new(common.NoticeResponse)
	key := singleflight.Key(constants.SingleflightNoticePrefix, req.PageNum)
	result, err := singleflight.Do(key, func() (noticeResult, error) {
		list, total, err := service.NewCommonService(ctx, s.ClientSet, s.taskQueue).GetNotice(int(req.PageNum))
		if err != nil {
			return noticeResult{}, err
		}
		return noticeResult{list: list, total: total}, nil
	})
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Notices = pack.BuildNoticeList(result.list)
	resp.Total = int64(result.total)
	return resp, nil
}

func (s *CommonServiceImpl) GetJobFair(ctx context.Context, req *common.JobFairRequest) (resp *common.JobFairResponse, err error) {
	resp = new(common.JobFairResponse)

	key := singleflight.Key(constants.SingleflightJobFairPrefix, req.Month)
	events, err := singleflight.Do(key, func() ([]*kitexmodel.JobFairEvent, error) {
		return service.NewCommonService(ctx, s.ClientSet, s.taskQueue).GetJobFair(req.Month)
	})
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Events = events
	return resp, nil
}

func (s *CommonServiceImpl) GetContributorInfo(ctx context.Context,
	_ *common.GetContributorInfoRequest,
) (resp *common.GetContributorInfoResponse, err error) {
	resp = new(common.GetContributorInfoResponse)
	contributors, err := service.NewCommonService(ctx, s.ClientSet, nil).GetContributorInfo()
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.FzuhelperApp = contributors[constants.ContributorFzuhelperAppKey]
	resp.FzuhelperServer = contributors[constants.ContributorFzuhelperServerKey]
	resp.Jwch = contributors[constants.ContributorJwchKey]
	resp.Yjsy = contributors[constants.ContributorYJSYKey]
	return resp, nil
}

func (s *CommonServiceImpl) GetToolboxConfig(ctx context.Context, req *common.GetToolboxConfigRequest) (resp *common.GetToolboxConfigResponse, err error) {
	resp = new(common.GetToolboxConfigResponse)
	configs, err := service.NewCommonService(ctx, s.ClientSet, s.taskQueue).GetToolboxConfig(ctx, req)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Config = pack.BuildToolboxConfigList(configs)
	return resp, nil
}

func (s *CommonServiceImpl) CreateToolboxConfig(ctx context.Context,
	req *common.CreateToolboxConfigRequest,
) (resp *common.CreateToolboxConfigResponse, err error) {
	resp = new(common.CreateToolboxConfigResponse)
	config, err := service.NewCommonService(ctx, s.ClientSet, s.taskQueue).CreateToolboxConfig(
		ctx,
		req.Secret,
		&model.ToolboxConfig{
			ToolID:    req.ToolId,
			Visible:   req.Visible,
			Name:      req.Name,
			Icon:      req.Icon,
			Type:      req.Type,
			Message:   req.Message,
			Extra:     req.Extra,
			StudentID: req.StudentId,
			Platform:  req.Platform,
			Version:   req.Version,
		},
	)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Config = pack.BuildToolboxConfigDetail(config)
	return resp, nil
}

func (s *CommonServiceImpl) ListToolboxConfigs(ctx context.Context,
	req *common.ListToolboxConfigsRequest,
) (resp *common.ListToolboxConfigsResponse, err error) {
	resp = new(common.ListToolboxConfigsResponse)
	configs, total, err := service.NewCommonService(ctx, s.ClientSet, s.taskQueue).ListToolboxConfigs(
		ctx,
		req.Secret,
		req.GetPageNum(),
		req.GetPageSize(),
		toolbox.ListToolboxConfigsFilter{
			ToolID:     req.ToolId,
			StudentID:  req.StudentId,
			Platform:   req.Platform,
			MinVersion: req.Version,
		},
	)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Config = pack.BuildToolboxConfigDetailList(configs)
	resp.Total = total
	return resp, nil
}

func (s *CommonServiceImpl) GetToolboxConfigByID(ctx context.Context,
	req *common.GetToolboxConfigByIDRequest,
) (resp *common.GetToolboxConfigByIDResponse, err error) {
	resp = new(common.GetToolboxConfigByIDResponse)
	config, err := service.NewCommonService(ctx, s.ClientSet, s.taskQueue).GetToolboxConfigByID(ctx, req.Secret, req.ConfigId)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Config = pack.BuildToolboxConfigDetail(config)
	return resp, nil
}

func (s *CommonServiceImpl) UpdateToolboxConfig(ctx context.Context,
	req *common.UpdateToolboxConfigRequest,
) (resp *common.UpdateToolboxConfigResponse, err error) {
	resp = new(common.UpdateToolboxConfigResponse)
	config, err := service.NewCommonService(ctx, s.ClientSet, s.taskQueue).UpdateToolboxConfig(
		ctx,
		req.Secret,
		req.ConfigId,
		&model.ToolboxConfig{
			ToolID:    req.ToolId,
			Visible:   req.Visible,
			Name:      req.Name,
			Icon:      req.Icon,
			Type:      req.Type,
			Message:   req.Message,
			Extra:     req.Extra,
			StudentID: req.StudentId,
			Platform:  req.Platform,
			Version:   req.Version,
		},
	)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.Config = pack.BuildToolboxConfigDetail(config)
	return resp, nil
}

func (s *CommonServiceImpl) DeleteToolboxConfig(ctx context.Context,
	req *common.DeleteToolboxConfigRequest,
) (resp *common.DeleteToolboxConfigResponse, err error) {
	resp = new(common.DeleteToolboxConfigResponse)
	err = service.NewCommonService(ctx, s.ClientSet, s.taskQueue).DeleteToolboxConfig(ctx, req.Secret, req.ConfigId)
	resp.Base = base.BuildBaseResp(err)
	return resp, nil
}

func (s *CommonServiceImpl) TracePing(ctx context.Context, req *common.TracePingRequest) (resp *common.TracePingResponse, err error) {
	// log with trace context
	logger.WithCtx(ctx).Info("RPC trace ping request received")

	resp = new(common.TracePingResponse)
	resp.Base = base.BuildSuccessResp()
	resp.Message = "pong"
	return resp, nil
}

func (s *CommonServiceImpl) GetSignedLocationApiUrl(
	ctx context.Context,
	req *common.GetSignedLocationApiUrlRequest,
) (resp *common.GetSignedLocationApiUrlResponse, err error) {
	resp = new(common.GetSignedLocationApiUrlResponse)

	signedURL, headers, err := service.NewCommonService(ctx, s.ClientSet, s.taskQueue).GetSignedApiUrl(req.Location)
	resp.Base = base.BuildBaseResp(err)
	if err != nil {
		return resp, nil
	}
	resp.SignedUrl = signedURL
	resp.Headers = headers
	return resp, nil
}
