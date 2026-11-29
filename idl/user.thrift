namespace go user

include "model.thrift"

// for backend testing
struct GetLoginDataRequest {
    1: required string id
    2: required string password
}

struct GetLoginDataResponse {
    1: required model.BaseResp base,
    2: required string id
    3: required string cookies
}

struct GetUserInfoRequest {
}

struct GetUserInfoResponse {
    1: required model.BaseResp base,
    2: optional model.UserInfo data,
}

struct GetLoginDataForYJSYRequest {
    1: required string id
    2: required string password
}

struct GetLoginDataForYJSYResponse {
    1: required model.BaseResp base,
    2: required string id
    3: required string cookies
}

struct GetInvitationCodeRequest {
    1: optional bool isRefresh
}

struct GetInvitationCodeResponse {
    1: required model.BaseResp base,
    2: required string invitation_code,
    3: required i64 expire_at
}

struct BindInvitationRequest {
    1: required string invitation_code
}

struct BindInvitationResponse {
    1: required model.BaseResp base,
}

struct GetFriendListRequest {
}

struct GetFriendListResponse {
    1: required model.BaseResp base,
    2: optional list<model.UserFriendInfo> data
}

struct DeleteFriendRequest {
    1:required string id
}

struct DeleteFriendResponse {
    1: required model.BaseResp base,
}

struct VerifyFriendRequest {
    1: required string id,
    2: required string friend_id
}

struct VerifyFriendResponse {
    1: required model.BaseResp base,
    2: required bool friend_exist
}

struct CancelInviteRequest {
}

struct CancelInviteResponse{
    1: required model.BaseResp base,
}

struct GetFriendMaxNumRequest {
}

struct GetFriendMaxNumResponse {
    1: required model.BaseResp base,
    2: required model.FriendMaxNumInfo data
}

struct ReorderFriendListRequest {
    1: required list<string> friend_ids
}

struct ReorderFriendListResponse {
    1: required model.BaseResp base,
}

// 学号由网关从已校验的登录身份取得。
struct SubmitAccountDeletionRequest {
    1: required string stu_id
}

struct SubmitAccountDeletionResponse {
    1: required model.BaseResp base
    2: optional model.AccountDeletionRecord record
}

struct ListAccountDeletionRequestsRequest {
    1: required string secret
    2: optional i64 page_num
    3: optional i64 page_size
    4: optional string status
}

struct ListAccountDeletionRequestsResponse {
    1: required model.BaseResp base
    2: optional list<model.AccountDeletionRecord> items
    3: required i64 total
}

struct CompleteAccountDeletionRequest {
    1: required string secret
    2: required i64 id
}

struct CancelAccountDeletionOnLoginRequest {
    1: required string stu_id
}

struct AccountDeletionActionResponse {
    1: required model.BaseResp base
}

service UserService {
    SubmitAccountDeletionResponse SubmitAccountDeletion(1: SubmitAccountDeletionRequest request),
    ListAccountDeletionRequestsResponse ListAccountDeletionRequests(1: ListAccountDeletionRequestsRequest request),
    AccountDeletionActionResponse CompleteAccountDeletion(1: CompleteAccountDeletionRequest request),
    AccountDeletionActionResponse CancelAccountDeletionOnLogin(1: CancelAccountDeletionOnLoginRequest request),
    GetLoginDataResponse GetLoginData(1: GetLoginDataRequest req),
    GetUserInfoResponse GetUserInfo(1: GetUserInfoRequest request),
    GetLoginDataForYJSYResponse GetGetLoginDataForYJSY(1: GetLoginDataForYJSYRequest request),
    GetInvitationCodeResponse GetInvitationCode(1: GetInvitationCodeRequest request),
    BindInvitationResponse BindInvitation(1: BindInvitationRequest request),
    GetFriendListResponse GetFriendList(1: GetFriendListRequest request),
    DeleteFriendResponse DeleteFriend(1: DeleteFriendRequest request),
    VerifyFriendResponse VerifyFriend(1: VerifyFriendRequest request),
    CancelInviteResponse CancelInvite(1: CancelInviteRequest request),
    GetFriendMaxNumResponse GetFriendMaxNum(1: GetFriendMaxNumRequest request),
    ReorderFriendListResponse ReorderFriendList(1: ReorderFriendListRequest request)
}
