import { createApp } from 'vue';

import App from './App.vue';
import { i18n, syncDocumentLanguage } from './i18n';
import { router } from './router';
import { installTheme } from './theme';
import './style.css';

syncDocumentLanguage();
installTheme();
createApp(App).use(i18n).use(router).mount('#app');
