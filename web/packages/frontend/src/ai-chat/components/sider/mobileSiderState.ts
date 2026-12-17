/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

import { createStore } from '../../services/store.js';

/** 移动端侧边栏抽屉：顶栏菜单按钮切换，点遮罩、切换会话或开启新对话后关闭 */
export const useMobileSider = createStore(() => ({ open: false }));

export const toggleMobileSider = () => useMobileSider.setState((state) => ({ open: !state.open }));

export const closeMobileSider = () => useMobileSider.setState({ open: false });
