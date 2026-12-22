import { createElement as h } from 'react';
import { createRoot } from 'react-dom/client';
import { Table, List, Tree, Descriptions, Card, Collapse, Tabs, Timeline, Statistic, Avatar, Image, Empty } from '@arco-design/web-react';

const records = [{ key: 'a', name: '北京', count: 12 }, { key: 'b', name: '上海', count: 8 }];
const treeData = [{ key: 'root', title: '区域', children: [{ key: 'a', title: '北京' }, { key: 'b', title: '上海' }] }];
const panels = [h(Tabs.TabPane, { key: 'a', title: '概览' }, '概览内容'), h(Tabs.TabPane, { key: 'b', title: '明细' }, '明细内容')];
const previewImage = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAAXNSR0IArs4c6QAAAA1JREFUGFdjEov9/x8AA1cCcv9q7/AAAAAASUVORK5CYII=';

const fixtures = {
  Table: h(Table, { pagination: false, columns: [{ title: '城市', dataIndex: 'name' }, { title: '数量', dataIndex: 'count' }], data: records }),
  List: h(List, { header: '城市', bordered: true, dataSource: records, render: (item) => h(List.Item, { key: item.key }, item.name) }),
  Tree: h(Tree, { treeData, defaultExpandAll: true, defaultSelectedKeys: ['a'] }),
  Descriptions: h(Descriptions, { title: '详情', border: true, column: 1, data: [{ label: '城市', value: '北京' }] }),
  Card: h(Card, { title: '标题', bordered: true }, '卡片内容'),
  Collapse: h(Collapse, { defaultActiveKey: ['a'] },
    h(Collapse.Item, { name: 'a', header: '展开项' }, '折叠面板内容'),
    h(Collapse.Item, { name: 'b', header: '收起项' }, '隐藏内容')),
  Tabs: h('div', null, h(Tabs, { defaultActiveTab: 'a' }, panels), h(Tabs, { defaultActiveTab: 'a', type: 'capsule' }, panels)),
  Timeline: h(Timeline, null,
    h(Timeline.Item, { label: '周一' }, '开始'),
    h(Timeline.Item, { label: '周二' }, '完成')),
  Statistic: h(Statistic, { title: '记录数', value: 128 }),
  Avatar: h(Avatar.Group, null, h(Avatar, null, '李'), h(Avatar, null, '周')),
  Image: h(Image, { src: previewImage, width: 96, height: 54, title: '示例', preview: false }),
  Empty: h(Empty, { description: '暂无数据' }),
};

globalThis.mountReference = (name) => {
  createRoot(document.querySelector('main')).render(fixtures[name]);
};
