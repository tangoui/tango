import { createElement as h } from 'react';
import { createRoot } from 'react-dom/client';
import {
  Affix, Anchor, AutoComplete, BackTop, Button, Calendar, Carousel, Cascader,
  ColorPicker, Divider, Grid, InputNumber, InputTag, Layout, Link, Mentions,
  PageHeader, Rate, ResizeBox, Result, Slider, Space, Transfer, TreeSelect,
  Typography, VerificationCode, Watermark,
} from '@arco-design/web-react';

const records = [
  { key: 'a', label: '北京', title: '北京', value: 'a' },
  { key: 'b', label: '上海', title: '上海', value: 'b' },
];
const target = () => document.querySelector('main');
const button = (text) => h(Button, null, text);
const sample = (label, style = {}) => h('div', { className: 'sample-block', style }, label);

const fixtures = {
  Affix: () => h(Affix, { offsetTop: 30 }, button('固定操作')),
  Anchor: () => h(Anchor, null, h(Anchor.Link, { href: '#details', title: '详情' })),
  AutoComplete: () => h('div', { className: 'input-fixture' }, h(AutoComplete, { data: ['北京', '上海'], placeholder: '搜索' })),
  BackTop: () => h(BackTop, { visibleHeight: 0 }),
  Calendar: () => h(Calendar, { panel: true, style: { width: 320 } }),
  Carousel: () => h(Carousel, { style: { width: 330, height: 130 }, showArrow: 'always' },
    sample('第一页', { height: 130 }), sample('第二页', { height: 130 })),
  Cascader: () => h(Cascader, { options: [{ label: '城市', value: 'city', children: records }], placeholder: '请选择' }),
  ColorPicker: () => h(ColorPicker, { defaultValue: '#165dff', triggerProps: { popupVisible: true } }),
  Divider: () => h(Divider, null, '分隔线'),
  Grid: () => h(Grid.Row, { gutter: 12 }, h(Grid.Col, { span: 12 }, sample('半宽')), h(Grid.Col, { span: 12 }, sample('半宽'))),
  InputNumber: () => h('div', { className: 'input-fixture' }, h(InputNumber, { defaultValue: 24, mode: 'button' })),
  InputTag: () => h(InputTag, { defaultValue: ['北京', '上海'] }),
  Layout: () => h(Layout, null, h(Layout.Header, null, sample('页头')), h(Layout.Content, null, sample('主体'))),
  Link: () => h(Link, { href: '#details' }, '查看详情'),
  Mentions: () => h(Mentions, { options: records, placeholder: '@ 提及' }),
  PageHeader: () => h(PageHeader, { title: '页头', subTitle: '页面说明', onBack: () => {} }),
  Rate: () => h(Rate, { defaultValue: 3 }),
  ResizeBox: () => h(ResizeBox.Split, { style: { height: 110 }, panes: [sample('左侧'), sample('右侧')] }),
  Result: () => h(Result, { status: 'success', title: '保存成功', subTitle: '内容已写入' }),
  Slider: () => h(Slider, { defaultValue: 40, style: { width: 275 } }),
  Space: () => h(Space, null, button('保存'), button('取消')),
  Transfer: () => h(Transfer, { dataSource: records, defaultTargetKeys: ['b'] }),
  TreeSelect: () => h(TreeSelect, { treeData: records, placeholder: '选择节点' }),
  Typography: () => h('div', null, h(Typography.Title, { heading: 3 }, '标题'),
    h(Typography.Paragraph, null, '示例正文 ', h(Typography.Text, { mark: true }, '标记'))),
  VerificationCode: () => h(VerificationCode, { length: 4, defaultValue: '12' }),
  Watermark: () => h(Watermark, { content: 'Tango' }, sample('示例内容', { height: 120 })),
};

globalThis.mountReference = (name) => {
  createRoot(target()).render(fixtures[name]());
};
