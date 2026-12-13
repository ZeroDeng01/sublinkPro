import { loadAll, YAMLException } from 'js-yaml';

// 规则集可达数 MB，在后台检查原文，不重新序列化模板。
self.onmessage = ({ data: { version, text } }) => {
  const errors = [];
  try {
    loadAll(text);
  } catch (error) {
    if (!(error instanceof YAMLException)) throw error;
    // 未闭合的引号或括号会报在文件末尾，标到最后一个可见字符上。
    const offset = Math.min(error.mark.position, text.trimEnd().length - 1);
    errors.push({ offset, message: error.reason });
  }
  self.postMessage({ version, errors });
};
