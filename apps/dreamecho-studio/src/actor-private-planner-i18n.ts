import type {StudioCatalog} from './i18n-core.ts';
export const actorPrivatePlannerCatalog={
 title:{zh:'角色私人规划与公开表达',en:'Private planning and public expression'},
 intro:{zh:'角色先根据自己的已授权配置与实际获知进行有限选择，再由公开模型生成台词。导演只读取公开内容。',en:'The actor chooses from permitted instructions using its own authorized configuration and acquired knowledge. A separate public model produces dialogue. The director sees public content only.'},
 unavailable:{zh:'当前角色的配置或授权尚不可用。',en:'Configuration or authority for this actor is unavailable.'},
 disabled:{zh:'仅使用公开演出',en:'Public performance only'},enabled:{zh:'私人规划后公开表达',en:'Private planning, then public expression'},
 mode:{zh:'角色行为模式',en:'Actor behavior mode'},privateModel:{zh:'私人规划模型',en:'Private planning model'},publicModel:{zh:'公开台词模型',en:'Public dialogue model'},choose:{zh:'选择已配置模型',en:'Select a configured model'},
 read:{zh:'允许此角色读取自己的私人配置与已授权认知',en:'Allow this actor to read its own private configuration and authorized knowledge'},
 plan:{zh:'允许此角色将已授权私人内容用于自己的规划',en:'Allow this actor to use authorized private content for its own planning'},
 disclosure:{zh:'明确允许公开表达的有限指令',en:'Finite instructions explicitly permitted for public expression'},
 disclosureNote:{zh:'选中的指令本身可能透露角色的倾向。私人聊天来源仍须有独立披露许可；这里不授权公开原文。',en:'A selected instruction can reveal the actor’s inclination. Private conversation sources still require independent disclosure permission; this does not authorize publishing their text.'},
 fallback:{zh:'按已报价的公开模式降级（当前尚未开放）',en:'Quoted public-only fallback (not yet available)'},
 costs:{zh:'每个角色需要分别报价的私人规划与公开台词调用。缺少完整模型、许可或预算时不可启用。',en:'Private planning and public dialogue are separately quoted calls for each actor. Complete model routes, permissions and budgets are required.'},
 save:{zh:'保存此发布版本的角色设置',en:'Save actor settings for this release'},saving:{zh:'正在保存…',en:'Saving…'},saved:{zh:'已保存到此发布版本。修改设置需创建新的发布授权。',en:'Saved for this release. Changes require a new release authorization.'},
 unknown:{zh:'保存结果尚未确认。请读取原请求状态，不要重复提交。',en:'Save outcome is unconfirmed. Read the original request status before submitting again.'},
 inspect:{zh:'读取原请求状态',en:'Read original request status'},
 invalid:{zh:'请完成当前角色的独立模型、两项私人用途许可及公开指令选择。',en:'Choose the independent models, both private-purpose permissions and permitted public instructions for this actor.'},
 ACKNOWLEDGE:{zh:'回应当前公开内容',en:'Acknowledge public content'},ASK_PUBLIC_QUESTION:{zh:'询问公开问题',en:'Ask a public question'},DECLINE_POLITELY:{zh:'礼貌拒绝',en:'Decline politely'},EXPRESS_CAUTION:{zh:'表达谨慎',en:'Express caution'},OFFER_PUBLIC_HELP:{zh:'提出公开帮助',en:'Offer public help'},
} satisfies StudioCatalog;
