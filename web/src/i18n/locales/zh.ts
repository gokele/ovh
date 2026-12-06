import { serverSafetyApiZh } from "./modules/server-safety.zh";
import { liveChatZh, liveChatApiZh } from "./modules/live-chat.zh";
import { supportZh, supportApiZh } from "./modules/support.zh";
/**
 * 中文语言包(默认语言,文案的唯一事实来源 —— 英文包对照这里翻译)。
 * 按模块前缀组织;`api.*` 命名空间对应后端错误码(lib/api-error.ts),
 * 由 tools/gen-api-codes.py 生成的 api-zh.generated.ts 提供。
 */
import { apiZh } from "./api-zh.generated";
import { snipePagesZh } from "./modules/snipe-pages.zh";
import { settingsPagesZh } from "./modules/settings-pages.zh";
import { ctrlDialogsZh } from "./modules/ctrl-dialogs.zh";
import { watchPagesZh } from "./modules/watch-pages.zh";
import { maintDialogsZh } from "./modules/maint-dialogs.zh";
import { vpsDialogsZh } from "./modules/vps-dialogs.zh";
import { commonLayerZh } from "./modules/common-layer.zh";

export const zh = {
  orderDuration: {
    label: "购买时长", default: "默认", months: "{{count}} 个月", months_other: "{{count}} 个月", years: "{{count}} 年", years_other: "{{count}} 年",
    loading: "正在查询 OVH 可选周期…",
    hint: "可选周期来自当前账户的 OVH 销售目录。",
    unverified: "当前暂无法确认可选周期，可先保存预订；执行时会按所选时长核验。",
    unsupported: "该账户的此型号不支持所选周期，请选择其他购买时长。",
    prepaid: "本次按所选周期结算，年付涉及全年费用。实际金额及续费规则以 OVH 订单为准。",
  },

  nav: {
    appName: "OVH 控制台",
    group: {
      overview: "概览",
      sniping: "抢购",
      monitor: "监控",
      instances: "实例",
      system: "系统",
    },
    tab: { servers: "服务器列表", queue: "抢购队列", monitor: "服务器监控" },
    dashboard: "仪表盘",
    servers: "服务器列表",
    serversShort: "服务器",
    queue: "抢购队列",
    queueShort: "队列",
    serverMonitor: "服务器监控",
    monitorShort: "监控",
    vpsMonitor: "VPS 补货",
    serverControl: "服务器控制",
    vpsControl: "VPS 控制",
    account: "账户管理",
    history: "抢购历史",
    orders: "订单状态",
    logs: "详细日志",
    settings: "API 设置",
    home: "首页",
    overview: "总览",
  },
  common: {
    refresh: "刷新",
    retry: "重试",
    cancel: "取消",
    confirm: "确认",
    close: "关闭",
    save: "保存",
    delete: "删除",
    edit: "编辑",
    loading: "加载中…",
    empty: "暂无数据",
    readFailed: "读取失败",
    copy: "复制",
    copied: "已复制",
    search: "搜索",
    all: "全部",
    enabled: "已启用",
    disabled: "已停用",
    unknown: "未知",
    language: "语言",
    appearance: "外观",
    checkNetwork: "请检查网络与 API 设置后重试",
    networkError: "网络错误:请求没有到达后端,检查网络后重试",
  },
  lang: {
    switched: "语言:{{name}}",
    current: "当前:{{name}}。点击切换到{{next}}",
    toggle: "切换语言,当前{{name}}",
  },
  // 后端错误码 → 中文(由脚本生成,与 Go 端 message 默认值一致)
  api: { RENEWAL_INVALID_REQUEST: "请填写有效的续费方式与周期。", RENEWAL_MODE_UNAVAILABLE: "OVH 当前未允许该服务使用所选续费方式，请刷新后重试。", OPTION_RENEWAL_INVALID: "请选择账户和附加服务，并确认开启自动续费。", OPTION_RENEWAL_NOT_FOUND: "无法确认该附加服务属于当前服务器。", ...apiZh, ...supportApiZh, ...liveChatApiZh, ...serverSafetyApiZh, QUEUE_ALREADY_ORDERED: "该任务已下单,不能再次启动。如需再买,请新建任务。" },
  ...snipePagesZh,
  ...settingsPagesZh,
  ...supportZh,
  ...liveChatZh,
  ...ctrlDialogsZh,
  ...watchPagesZh,
  ...maintDialogsZh,
  ...vpsDialogsZh,
  ...commonLayerZh,
};
