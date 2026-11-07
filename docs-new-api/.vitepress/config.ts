import { defineConfig } from 'vitepress'

export default defineConfig({
  base: '/docs/',
  lang: 'zh-CN',
  title: 'AI API 文档',
  titleTemplate: ':title | API 文档',
  description: 'AI 模型 API 接入与接口文档',
  cleanUrls: true,
  head: [
    ['meta', { name: 'theme-color', content: '#7259ff' }],
    [
      'link',
      {
        rel: 'icon',
        href: '/docs/favicon.svg'
      }
    ]
  ],
  themeConfig: {
    siteTitle: 'API 文档',
    nav: [
      { text: '首页', link: '/' },
      { text: '快速开始', link: '/guide/quick-start' },
      { text: 'API 文档', link: '/api/' }
    ],
    sidebar: {
      '/guide/': [
        {
          text: '开始使用',
          items: [
            { text: '快速开始', link: '/guide/quick-start' },
            { text: '用户操作手册', link: '/guide/user-guide' }
          ]
        }
      ],
      '/api/': [
        {
          text: 'API 文档',
          items: [
            { text: '文档概览', link: '/api/' },
            { text: '模型查询', link: '/api/models' },
            { text: '错误说明', link: '/api/errors' }
          ]
        },
        {
          text: '文本',
          items: [
            { text: '聊天 API', link: '/api/chat' },
            { text: 'Responses API', link: '/api/responses' }
          ]
        },
        {
          text: '图像',
          collapsed: false,
          items: [
            { text: 'GPT Image 2 图片 API', link: '/api/gpt-image' },
            { text: 'Grok Imagine Image 2.0', link: '/api/grok-image' },
            { text: 'Google Gemini 图片 API', link: '/api/google-image' },
            { text: 'Dola Seedream 5.0 Pro', link: '/api/dola-seedream-5' },
            { text: 'Qwen / GPT Image 2.5 / Seedream', link: '/api/image-generation' }
          ]
        },
        {
          text: 'Seedance',
          collapsed: false,
          items: [
            { text: 'Seedance 视频 API', link: '/api/seedance/' },
            { text: '素材文件 API', link: '/api/seedance/files' }
          ]
        },
        {
          text: 'MiniMax',
          collapsed: false,
          items: [
            { text: 'MiniMax H3 视频 API', link: '/api/minimax/' },
            { text: 'H3 NSFW 视频 API', link: '/api/minimax/h3-nsfw' }
          ]
        }
      ]
    },
    search: {
      provider: 'local',
      options: {
        translations: {
          button: { buttonText: '搜索文档', buttonAriaLabel: '搜索文档' },
          modal: {
            noResultsText: '没有找到相关内容',
            resetButtonTitle: '清除查询条件',
            footer: {
              selectText: '选择',
              navigateText: '切换',
              closeText: '关闭'
            }
          }
        }
      }
    },
    outline: { level: [2, 3], label: '本页目录' },
    docFooter: { prev: '上一篇', next: '下一篇' },
    returnToTopLabel: '返回顶部',
    sidebarMenuLabel: '菜单',
    darkModeSwitchLabel: '外观',
    lightModeSwitchTitle: '切换到浅色模式',
    darkModeSwitchTitle: '切换到深色模式',
    notFound: {
      title: '页面不存在',
      quote: '请检查地址，或返回文档首页继续浏览。',
      linkLabel: '返回首页',
      linkText: '返回首页'
    }
  }
})
