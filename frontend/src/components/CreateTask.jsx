import React, { useState } from 'react';
import {
  Form,
  Input,
  Select,
  Button,
  Card,
  Upload,
  message,
  Progress,
  Typography,
  Space,
  Alert,
} from 'antd';
import {
  UploadOutlined,
  PlusOutlined,
  ArrowLeftOutlined,
} from '@ant-design/icons';
import { taskAPI } from '../services/api';

const { Title } = Typography;
const { Option } = Select;
const { TextArea } = Input;

const CreateTask = ({ onBack, onSuccess }) => {
  const [form] = Form.useForm();
  const [loading, setLoading] = useState(false);
  const [taskId, setTaskId] = useState(null);
  const [uploadProgress, setUploadProgress] = useState(0);
  const [uploading, setUploading] = useState(false);
  const [file, setFile] = useState(null);
  const [step, setStep] = useState(1);

  const beforeUpload = (file) => {
    const isFastq = file.name.endsWith('.fastq') || file.name.endsWith('.fq') || file.name.endsWith('.fastq.gz') || file.name.endsWith('.fq.gz');
    if (!isFastq) {
      message.error('请上传FASTQ格式的文件！');
      return false;
    }
    const isLt2G = file.size / 1024 / 1024 / 1024 < 2;
    if (!isLt2G) {
      message.error('文件大小不能超过2GB！');
      return false;
    }
    setFile(file);
    return false;
  };

  const handleCreateTask = async (values) => {
    setLoading(true);
    try {
      const data = await taskAPI.createTask(values);
      setTaskId(data.taskId);
      message.success('任务创建成功！');
      setStep(2);
    } catch (error) {
      message.error('任务创建失败，请重试！');
    } finally {
      setLoading(false);
    }
  };

  const handleUploadFile = async () => {
    if (!file || !taskId) {
      message.error('请选择文件并创建任务！');
      return;
    }

    setUploading(true);
    try {
      await taskAPI.uploadFastq(taskId, file, (progress) => {
        setUploadProgress(progress);
      });
      message.success('文件上传成功！任务已提交分析。');
      setTimeout(() => {
        onSuccess && onSuccess();
      }, 2000);
    } catch (error) {
      message.error('文件上传失败，请重试！');
    } finally {
      setUploading(false);
    }
  };

  return (
    <div style={{ padding: '24px', maxWidth: 800, margin: '0 auto' }}>
      <Button
        icon={<ArrowLeftOutlined />}
        onClick={onBack}
        style={{ marginBottom: 16 }}
      >
        返回任务列表
      </Button>

      <Card>
        <Title level={3} style={{ marginBottom: 24 }}>
          创建基因测序分析任务
        </Title>

        {step === 1 && (
          <Form
            form={form}
            layout="vertical"
            onFinish={handleCreateTask}
            initialValues={{
              referenceGenome: 'hg38',
            }}
          >
            <Form.Item
              name="sampleName"
              label="样本名称"
              rules={[
                { required: true, message: '请输入样本名称' },
                { min: 2, message: '样本名称至少2个字符' },
              ]}
            >
              <Input placeholder="例如: sample_001" />
            </Form.Item>

            <Form.Item
              name="referenceGenome"
              label="参考基因组"
              rules={[{ required: true, message: '请选择参考基因组' }]}
            >
              <Select>
                <Option value="hg38">Human (GRCh38/hg38)</Option>
                <Option value="hg19">Human (GRCh37/hg19)</Option>
                <Option value="mm10">Mouse (GRCm38/mm10)</Option>
                <Option value="rn6">Rat (RGSC 6.0/rn6)</Option>
              </Select>
            </Form.Item>

            <Form.Item name="description" label="样本描述">
              <TextArea
                rows={4}
                placeholder="请输入样本的相关描述信息（可选）"
              />
            </Form.Item>

            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                icon={<PlusOutlined />}
                loading={loading}
                size="large"
              >
                创建任务
              </Button>
            </Form.Item>
          </Form>
        )}

        {step === 2 && (
          <Space direction="vertical" style={{ width: '100%' }} size="large">
            <Alert
              message="任务创建成功"
              description={`任务ID: ${taskId}，请上传FASTQ文件开始分析。`}
              type="success"
              showIcon
            />

            <Upload
              beforeUpload={beforeUpload}
              onRemove={() => setFile(null)}
              fileList={file ? [file] : []}
              maxCount={1}
              accept=".fastq,.fq,.fastq.gz,.fq.gz"
            >
              <Button icon={<UploadOutlined />}>选择FASTQ文件</Button>
            </Upload>

            {file && (
              <div>
                <p>已选择文件: {file.name}</p>
                <p>文件大小: {(file.size / 1024 / 1024).toFixed(2)} MB</p>
              </div>
            )}

            {uploading && (
              <Progress
                percent={uploadProgress}
                status="active"
                strokeColor={{
                  '0%': '#108ee9',
                  '100%': '#87d068',
                }}
              />
            )}

            <Button
              type="primary"
              size="large"
              icon={<UploadOutlined />}
              onClick={handleUploadFile}
              loading={uploading}
              disabled={!file}
            >
              {uploading ? '上传中...' : '上传并开始分析'}
            </Button>
          </Space>
        )}
      </Card>
    </div>
  );
};

export default CreateTask;
