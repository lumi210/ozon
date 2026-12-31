import { createApp } from 'vue';
import Antd from 'ant-design-vue';
import 'ant-design-vue/dist/reset.css';
import App from './App.vue';
import './style.css';
import '../src/stitch-fonts.css';
import './stitch-admin.css';
createApp(App).use(Antd).mount('#app');
