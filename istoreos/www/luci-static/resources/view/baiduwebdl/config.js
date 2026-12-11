'use strict';
'require view';
'require form';
'require uci';
'require rpc';
'require poll';

var callServiceList = rpc.declare({
	object: 'service',
	method: 'list',
	params: ['name'],
	expect: { '': {} }
});

function getServiceStatus() {
	return L.resolveDefault(callServiceList('baiduwebdl'), {}).then(function (res) {
		try {
			var instances = res.baiduwebdl && res.baiduwebdl.instances;
			if (instances) {
				for (var key in instances) {
					if (instances[key] && instances[key].running) {
						return true;
					}
				}
			}
		} catch (e) {}
		return false;
	});
}

function renderStatusBar(isRunning, port) {
	var webUrl = window.location.protocol + '//' + window.location.hostname + ':' + (port || '8095') + '/';
	if (isRunning) {
		return E('div', { style: 'display:flex;align-items:center;gap:12px;flex-wrap:wrap;padding:6px 0;' }, [
			E('span', { style: 'color:#16a34a;font-weight:bold;' }, '● 百度网盘极速Web 运行中（端口 ' + port + '）'),
			E('a', {
				'class': 'cbi-button cbi-button-apply',
				'href': webUrl,
				'target': '_blank',
				'rel': 'noopener noreferrer'
			}, '🚀 打开 Web 控制台')
		]);
	}
	return E('div', { style: 'padding:6px 0;' }, [
		E('span', { style: 'color:#dc2626;font-weight:bold;' }, '● 百度网盘极速Web 未运行')
	]);
}

return view.extend({
	load: function () {
		return Promise.all([
			uci.load('baiduwebdl'),
			getServiceStatus()
		]);
	},

	render: function (data) {
		var isRunning = data[1];
		var port = uci.get('baiduwebdl', 'main', 'port') || '8095';

		var m = new form.Map(
			'baiduwebdl',
			'百度网盘极速Web (BaiduWebDL)',
			'纯原生 Web 多线程百度网盘下载客户端（零 Docker、零 VNC、内置扫码登录、公网防爆破鉴权与可视化目录选择）。'
		);

		var sStatus = m.section(form.NamedSection, 'main', 'main');
		sStatus.anonymous = true;
		sStatus.render = function () {
			var statusBox = E('div', { 'class': 'cbi-section', 'id': 'baiduwebdl_status_box' }, [
				E('div', { 'class': 'cbi-value' }, [
					E('label', { 'class': 'cbi-value-title' }, '运行状态'),
					E('div', { 'class': 'cbi-value-field', 'id': 'baiduwebdl_status_inner' }, [
						renderStatusBar(isRunning, port)
					])
				])
			]);

			poll.add(function () {
				return getServiceStatus().then(function (running) {
					var inner = document.getElementById('baiduwebdl_status_inner');
					if (inner) {
						var curPort = uci.get('baiduwebdl', 'main', 'port') || '8095';
						inner.innerHTML = '';
						inner.appendChild(renderStatusBar(running, curPort));
					}
				});
			}, 3);

			return statusBox;
		};

		var s = m.section(form.NamedSection, 'main', 'main', '基本设置');
		s.anonymous = true;

		var o = s.option(form.Flag, 'enabled', '启用服务', '勾选后随路由器开机自动启动');
		o.default = '1';
		o.rmempty = false;

		o = s.option(form.Value, 'port', '监听端口', 'Web 控制台访问端口（默认 8095）');
		o.datatype = 'port';
		o.default = '8095';
		o.rmempty = false;

		o = s.option(form.Value, 'data_dir', '配置与任务存储目录', '存放登录密码哈希、百度会话与断点续传进度');
		o.default = '/etc/baiduwebdl';
		o.rmempty = false;

		o = s.option(form.Value, 'download_dir', '初始默认下载目录', '留空时自动检测 /mnt 下的外挂磁盘；进入 Web 控制台后也可通过图形界面随时选择保存目录');
		o.placeholder = '留空自动检测 /mnt/...';
		o.rmempty = true;

		return m.render();
	}
});
