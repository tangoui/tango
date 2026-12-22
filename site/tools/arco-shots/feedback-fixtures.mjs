import { createElement as h } from 'react';
import { createRoot } from 'react-dom/client';
import {
  Alert, Breadcrumb, Button, Drawer, Dropdown, Menu, Message, Modal, Notification,
  Pagination, Popconfirm, Popover, Progress, Skeleton, Spin, Steps, Tooltip,
} from '@arco-design/web-react';

const target = () => document.querySelector('main');
const button = (text) => h(Button, null, text);
const menuItems = [
  h(Menu.Item, { key: 'a' }, '概览'),
  h(Menu.Item, { key: 'b' }, '记录'),
  h(Menu.Item, { key: 'c', disabled: true }, '禁用'),
];

const fixtures = {
  Modal: () => h(Modal, { title: '标题', visible: true, getPopupContainer: target }, '对话框正文'),
  Drawer: () => h(Drawer, { title: '详情', visible: true, width: 340, getPopupContainer: target }, '抽屉内容'),
  Message: () => button('保存'),
  Notification: () => button('查看通知'),
  Popover: () => h(Popover, { title: '标题', content: '弹层正文', popupVisible: true, getPopupContainer: target }, button('气泡卡片')),
  Tooltip: () => h(Tooltip, { content: '文字提示', popupVisible: true, getPopupContainer: target }, button('提示')),
  Popconfirm: () => h(Popconfirm, { title: '确定删除？', popupVisible: true, getPopupContainer: target }, button('删除')),
  Alert: () => h('div', { className: 'fixture-stack' },
    h(Alert, { type: 'info', content: '提示' }), h(Alert, { type: 'warning', title: '注意', content: '请先保存' })),
  Progress: () => h('div', { className: 'fixture-stack' }, h(Progress, { percent: 65 }), h(Progress, { type: 'circle', percent: 65 })),
  Spin: () => h(Spin, { loading: true, tip: '加载中', style: { width: 240, height: 80 } }, h('span', null, '内容')),
  Skeleton: () => h(Skeleton, { loading: true, text: { rows: 3, width: ['70%', '100%', '50%'] } }),
  Menu: () => h(Menu, { defaultSelectedKeys: ['a'] }, menuItems),
  Dropdown: () => h(Dropdown, { droplist: h(Menu, null, menuItems), popupVisible: true, getPopupContainer: target }, button('下拉菜单')),
  Pagination: () => h(Pagination, { total: 80, defaultCurrent: 2 }),
  Breadcrumb: () => h(Breadcrumb, null, h(Breadcrumb.Item, null, '首页'), h(Breadcrumb.Item, null, '当前页')),
  Steps: () => h(Steps, { current: 2 }, h(Steps.Step, { title: '准备' }), h(Steps.Step, { title: '进行中' }), h(Steps.Step, { title: '结束' })),
};

globalThis.mountReference = (name) => {
  createRoot(target()).render(fixtures[name]());
  if (name === 'Message') {
    Message.config({ getContainer: () => target().parentElement });
    Message.success({ content: '保存成功', duration: 0, closable: true });
  }
  if (name === 'Notification') {
    Notification.config({ getContainer: () => target().parentElement });
    Notification.success({ title: '保存成功', content: '修改已保存', duration: 0 });
  }
};
