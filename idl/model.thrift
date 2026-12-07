namespace go model

struct BaseResp {
    1: i64 code,
    2: string msg,
}

// 由前端给的登陆信息，包括id和cookies, 这个struct仅用于测试返回数据，因为登录实现在前端完成，不会在实际项目中使用
struct LoginData {
    1: required string id         // 教务处给出的标识，它的组成是时间+学号
    2: required string cookies    // 登录凭证，访问资源的时候应该必须携带cookies
}

struct UserInfo {
    1: required string stu_id,
    2: required string name,
    3: required string birthday,
    4: required string sex,
    5: required string college,
    6: required string grade,
    7: required string major,
}

struct UserFriendInfo {
    1: required string stu_id,
    2: required string name,
    3: required string college,
    4: required string grade,
    5: required string major,
    6: required i64 created_at,
    7: required i64 order_seq,
}

struct FriendMaxNumInfo {
    1: required i64 max_num
}

// 账号注销申请。时间均为 Unix 毫秒，待处理记录没有处理时间。
struct AccountDeletionRecord {
    1: required i64 id
    2: required string stu_id
    3: required string status // pending、cancelled、completed
    4: required i64 first_submitted_at
    5: required i64 last_submitted_at
    6: required i64 cooldown_ends_at
    7: optional i64 resolved_at
}

// 空教室
struct Classroom {
    1: required string build            // 空教室所在楼，例 西三
    2: required string location         // 空教室，例 旗山西3-104
    3: required string capacity         // 可容纳人数，例 153人
    4: required string type             // 教师类型，例 智慧教室普通型
    // 5 空着用于兼容旧协议
    6: optional list<ClassroomSectionRange> free_ranges // 当天连续空闲节次（闭区间）
    7: optional list<ClassroomOccupancy> occupancies    // 当天占用记录
}

struct ClassroomSectionRange {
    1: required i32 start
    2: required i32 end
}

struct ClassroomOccupancy {
    1: required i32 start
    2: required i32 end
    3: required string event           // 上游课程或活动名称，可能包含教师信息
    4: required string occupant           // 上游班级或使用单位，保留原文
    5: required string raw_text         // 包含周次等信息的原始占用文本
    6: required i32 start_week          // 起始周次，未解析时为 0
    7: required i32 end_week            // 结束周次，未解析时为 0
}

// 考场信息
struct ExamRoomInfo {
    1: required string name            // 课程名
    2: required string credit          // 学分
    3: required string teacher         // 任课教师
    4: required string location        // 考场
    5: required string time            // 时间
    6: required string date            // 日期
}

// 课程安排
struct CourseScheduleRule {
    1: required string location         // 定制
    2: required i64 startClass          // 开始节数
    3: required i64 endClass            // 结束节数
    4: required i64 startWeek           // 起始周
    5: required i64 endWeek             // 结束周
    6: required i64 weekday             // 星期几
    7: required bool single             // 单周
    8: required bool double             // 双周
    9: required bool adjust             // 是否是调课
}

// 调课安排
struct CourseAdjustRule {
    1: required i64 oldWeek          // 原上课周数
    2: required i64 oldDay           // 原上课星期几，1-7
    3: required i64 oldStartClass    // 原上课开始节数
    4: required i64 oldEndClass      // 原上课结束节数
    5: required bool canceled        // 是否是取消课程的调课规则
    6: required i64 newWeek          // 调课后上课周数
    7: required i64 newDay           // 调课后上课星期几，1-7
    8: required i64 newStartClass    // 调课后上课开始节数
    9: required i64 newEndClass      // 调课后上课结束节数
    10: required string newLocation  // 调课后上课地点
}

// 课程信息
struct Course {
    1: required string name                             // 课程名称
    2: required string teacher                          // 教师
    3: required list<CourseScheduleRule> scheduleRules  // 排课规则
    4: required list<CourseAdjustRule> adjustRules      // 调课规则
    5: required string remark                           // 备注
    6: required string lessonplan                       // 授课计划
    7: required string syllabus                         // 教学大纲
    8: required string rawScheduleRules                 // (原始数据) 排课规则
    9: required string rawAdjust                        // (原始数据) 调课规则
    10: required string examType                        // 考试类型(用于查看是否免听)
    11: required string electiveType                    // 选课类型
}

struct CustomCourse {
    1: optional string id
    2: required string name
    3: optional string teacher
    4: required string location
    5: required i32 startClass
    6: required i32 endClass
    7: required i32 startWeek
    8: required i32 endWeek
    9: required i32 weekday
    10: required bool single
    11: required bool double
    12: optional string color
    13: optional string remark
}

// CourseListV2接口返回数据
struct CourseListV2 {
    1: required list<Course> courses
    2: required list<CustomCourse> custom_courses
    3: required list<ExamRoomInfo> exams
}

// 当前周数、学期、学年
struct LocateDate {
    1: required string week
    2: required string year
    3: required string term
    4: required string date
}

// 调课信息
struct AdjustCourse {
    1: required i64 id                  // 调课规则ID
    2: required bool enabled            // 是否启用
    3: required string year             // 年份
    4: required string term             // 学期
    5: required string from_date        // 原上课日期 YYYY-MM-DD
    6: required i64 from_week           // 原上课周数
    7: required i64 from_weekday        // 原上课星期几，1-7
    8: required string to_date          // 调课后上课日期 YYYY-MM-DD
    9: required i64 to_week             // 调课后上课周数
    10: required i64 to_weekday         // 调课后上课星期几，1-7
}


// 开屏页
struct Picture{
    1:i64 id,                           // sf自动生成的id
    3:string url,                       // 图片地址
    4:string href,                      // type字段的网址/uri
    5:string text,                      // 开屏页点击区域/工具箱图片下方文字区域的文字
    6:i64 type,                         // 1为空，2为页面跳转，3为app跳转
    7:optional i64 show_times,          // 开屏页被推送展示的次数
    8:optional i64 point_times,         // 点击查看开屏页的次数
    9:i64 duration,                     // 开屏时长（秒）
    10:optional i64 s_type,             // s_type,1为开屏页，2为轮播图，3为生日当天的开屏页
    11:i64 frequency,                   // 一天内的展示次数
    12:i64 start_at,                    // 开始推送的时间戳
    13:i64 end_at,                      // 结束推送的时间戳
    14:i64 start_time,                  // 比如6表示6点
    15:i64 end_time,                    // 比如24 这样就表示6-24点期间会推送该图片
    16:string regex,                    // 推送对象，通过正则里是否有学号来判断是否为推送目标
}


// 又拍云文件目录结构
struct UpYunFileDir {
    1: optional string basePath,        // 当前所在路径
    2: required list<string> files,     // 当前所在目录文件
    3: required list<string> folders,   // 当前所在目录下的文件夹
}

// 课程成绩
struct Score {
    1: required string credit           // 学分
    2: required string gpa              // 绩点
    3: required string name             // 课程名
    4: required string score            // 得分
    5: required string teacher          // 授课教师
    6: required string term             // 学期
    7: required string exam_type        // 考试类型
    8: required string elective_type    // 选修类型
    9: required string classroom        // 上课地点
}

// 绩点排名
struct GPABean {
    1: required string time             // 更新时间
    2: required list<GPAData> data      // 数据
}

// 绩点信息
struct GPAData {
    1: required string type             // 类型（如修读类别或总学分）
    2: required string value            // 信息（对应的信息）
}

// 学分统计字段
struct Credit {
    1: required string type
    2: required string gain
    3: required string total
}
// 统考成绩字段
struct UnifiedExam {
    1: required string name
    2: required string score
    3: required string term
}

// 学分详细数据项
struct CreditDetail {
    1: required string key
    2: required string value
}

// 学分分类
struct CreditCategory {
    1: required string type
    2: required list<CreditDetail> data
}

// 学分响应
typedef list<CreditCategory> CreditResponse

// 又拍云文件目录结构,兼容旧版安卓
struct PaperData {
    1: optional string base_path,       // 当前所在路径
    2: required list<string> files,     // 当前所在目录文件，使用required保证files不为nil
    3: required list<string> folders,   // 当前所在目录下的文件夹，使用required保证folders不为nil
}

struct PaperUrlData {
    1: required string url,
}

// ====== Common ======
// 校历
struct Term {
    1: optional string term_id
    2: optional string school_year
    3: optional string term
    4: optional string start_date
    5: optional string end_date
}

struct TermEvent {
    1: optional string name
    2: optional string start_date
    3: optional string end_date
}

struct TermList {
    1: optional string current_term
    2: optional list<Term> terms
}

struct TermInfo {
    1: optional string term_id
    2: optional string term
    3: optional string school_year
    4: optional list<TermEvent> events
}

struct NoticeInfo {
    1: optional string title
    2: optional string url
    3: optional string date
}

// 招聘会/宣讲会活动
struct JobFairEvent {
    1: required string id
    2: required string title
    3: required string place
    5: required i64 starts_at
    7: required string detail_url
}

struct Contributor {
  1: string name
  2: string avatar_url
  3: string url
  4: i64 contributions
}

struct ToolboxConfig {
    1: required i64 tool_id
    2: optional bool visible
    3: optional string name
    4: optional string icon
    5: optional string type
    6: optional string message
    7: optional string extra
    8: optional string platform
    9: optional i64 version
    10: optional i64 config_id
    11: optional string student_id
}

struct ToolboxConfigDetail {
    1: required i64 config_id
    2: required i64 tool_id
    3: required bool visible
    // Keep nullable fields in admin responses as explicit JSON null so a GET
    // response can be sent back as a complete PUT object.
    4: optional string name (go.tag = "json:\"name\"")
    5: optional string icon (go.tag = "json:\"icon\"")
    6: optional string type (go.tag = "json:\"type\"")
    7: optional string message (go.tag = "json:\"message\"")
    8: optional string extra (go.tag = "json:\"extra\"")
    9: optional string student_id (go.tag = "json:\"student_id\"")
    10: optional string platform (go.tag = "json:\"platform\"")
    11: optional i64 version (go.tag = "json:\"version\"")
}

// ====== END Common ======

// version
struct Version{
    1: optional string version_code
    2: optional string version_name
    3: optional bool force
    4: optional string changelog
    5: optional string url
}

// ====== OA ======

struct Feedback {
    1: required i64   report_id,
    2: required string stu_id,
    3: required string name,
    4: required string college,
    5: required string contact_phone,
    6: required string contact_qq,
    7: required string contact_email,

    8:  required string network_env,    // "2G"/"3G"/"4G"/"5G"/"wifi"/"unknown"
    9:  required bool   is_on_campus,    // true/false
    10: required string os_name,
    11: required string os_version,
    12: required string manufacturer,
    13: required string device_model,

    14: required string problem_desc,

    15: required string screenshots,     // JSON 字符串文本，如 "[]"
    16: required string app_version,
    17: required string version_history,  // JSON，建议 "[]"

    18: required string network_traces,   // JSON，允许对象或数组，建议 "[]"
    19: required string events,          // JSON，建议 "[]"
    20: required string user_settings     // JSON，建议 "{}"
}


struct FeedbackListItem {
    1: required i64    report_id,
    2: required string name,
    3: required string network_env,    // "2G"/"3G"/"4G"/"5G"/"wifi"/"unknown"
    4: required string problem_desc,
    6: required string app_version,
}

// ====== END OA ======

// ====== MCP ======

struct MCPAuth {
    1: required string account
    2: required string user_id
    3: required string cookies
}

// ====== END MCP ======
