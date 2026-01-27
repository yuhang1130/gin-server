
### Nodejs请求示例

```ts
import { HttpService } from "@nestjs/axios";
import { firstValueFrom } from "rxjs";
import FormData from "form-data";
import { AxiosError } from "axios";

export class HandleUploadBase64Dto {
  @IsOptional()
  @IsString()
  fileType?: string; // 图片类型 image/png, image/jpg, image/jpeg

  @IsOptional()
  @IsString()
  filename?: string;

  @IsString()
  @IsNotEmpty()
  imageBase64: string;
}

export interface CustomAxiosResponse<T> {
  data: CentralControlApiRes<T>;
  status: number;
  statusText: string;
  headers: any;
  config: any;
  request?: any;
}

async handleUploadBase64(data: HandleUploadBase64Dto) {
  try {
    // 清理 Base64 前缀 (如 "data:image/png;base64,")
    const cleanBase64 = data.imageBase64.replace(/^data:image\/\w+;base64,/, '');

    // 验证 Base64 格式
    if (!cleanBase64 || !/^[A-Za-z0-9+/=]+$/.test(cleanBase64)) {
      throw new CustomException(400, 'Invalid base64 format');
    }

    // 解码为 Buffer 并计算大小
    const buffer = Buffer.from(cleanBase64, 'base64');
    const fileSize = buffer.length;

    // 限制文件大小 (例如: 10MB)
    const MAX_FILE_SIZE = 10 * 1024 * 1024;
    if (fileSize > MAX_FILE_SIZE) {
      throw new CustomException(400, `File size exceeds limit: ${MAX_FILE_SIZE} bytes`);
    }

    // 确定文件类型和扩展名
    const fileType = data.fileType || 'image/png';
    const ext = fileType.split('/')[1] || 'png';

    // 生成文件名和存储路径
    const filename = data.filename || `snapshot_${dayjs().format('YYYYMMDDHHmmss')}.${ext}`;

    const form = new FormData();
    form.append('file', buffer, filename);

    const uploadResult = firstValueFrom<CustomAxiosResponse<any>>(
      this.httpService.post(`http://127.0.0.1:8090/api/files/upload`,
      form,
      {
          headers: form.getHeaders(), // 自动包含 boundary
        maxBodyLength: MAX_FILE_SIZE,
        timeout: 30000, // 30s超时
      })
    )
    .then(it => it.data)
    .catch((e: AxiosError) => {
      const errMsg = getErrMsg(e)
      const config = e.config
      this.logger.error('Request CentralControlApi Error. url: %s, body: %s, msg: %s', config?.url, config?.data, errMsg)
      // 这里统一处理网络请求错误，调用方不用try catch了
      return {code: 400, message: errMsg}
    })
    return uploadResult
  } catch (error) {
    this.logger.error('Failed to upload base64 image: %s', getErrMsg(error));
    throw error;
  }
}
```

### Go请求示例

```go
package main

import (
    "bufio"
    "bytes"
    "errors"
    "fmt"
    "mime/multipart"
    "net/http"
    "net/textproto"
    "os"
    "regexp"
    "strconv"
    "time"

    "github.com/your-org/your-project/logger" // 替换为您的实际日志包
)

// HandleUploadBase64Dto 与前端 DTO 结构体对应
type HandleUploadBase64Dto struct {
    ImageBase64 string `json:"imageBase64"`
    FileType    string `json:"fileType,omitempty"`
    Filename    string `json:"filename,omitempty"`
}

// UploadResult 上传结果结构
type UploadResult struct {
    Code    int    `json:"code"`
    Message string `json:"message"`
    Data    any    `json:"data,omitempty"`
}

// HandleUploadBase64 处理 Base64 图片上传
func HandleUploadBase64(dto HandleUploadBase64Dto) (*UploadResult, error) {
    // 🔑 1. 清理 Base64 前缀
    cleanBase64 := regexp.MustCompile(`^data:image/[^;]+;base64,`).ReplaceAllString(dto.ImageBase64, "")
    if cleanBase64 == "" {
        return nil, errors.New("invalid base64 format: missing data prefix")
    }

    // 🔑 2. 验证 Base64 格式
    if !regexp.MustCompile(`^[A-Za-z0-9+/=]+ $ `).MatchString(cleanBase64) {
        return nil, errors.New("invalid base64 format: contains invalid characters")
    }

    // 🔑 3. 解码为字节切片
    buffer, err := base64.StdEncoding.DecodeString(cleanBase64)
    if err != nil {
        return nil, fmt.Errorf("base64 decode failed: %w", err)
    }

    // 🔑 4. 检查文件大小 (10MB)
    const MAX_FILE_SIZE = 10 * 1024 * 1024 // 10MB
    if len(buffer) > MAX_FILE_SIZE {
        return nil, fmt.Errorf("file size exceeds limit: %d bytes", MAX_FILE_SIZE)
    }

    // 🔑 5. 确定文件类型和扩展名
    fileType := dto.FileType
    if fileType == "" {
        fileType = "image/png" // 默认类型
    }
    ext := "png"
    if idx := strings.Index(fileType, "/"); idx != -1 {
        ext = fileType[idx+1:]
    }

    // 🔑 6. 生成文件名
    filename := dto.Filename
    if filename == "" {
        filename = fmt.Sprintf("snapshot_%s.%s", time.Now().Format("20060102150405"), ext)
    }

    // 🔑 7. 构建 multipart 请求
    body := &bytes.Buffer{}
    writer := multipart.NewWriter(body)
    
    // 添加文件字段
    fileWriter, err := writer.CreateFormFile("file", filename)
    if err != nil {
        return nil, fmt.Errorf("create form file failed: %w", err)
    }
    if _, err = fileWriter.Write(buffer); err != nil {
        return nil, fmt.Errorf("write file content failed: %w", err)
    }
    
    // 添加其他字段 (如 userId)
    if dto.FileType != "" {
        if err = writer.WriteField("fileType", dto.FileType); err != nil {
            return nil, fmt.Errorf("add field failed: %w", err)
        }
    }
    
    // 关闭 writer
    if err = writer.Close(); err != nil {
        return nil, fmt.Errorf("close writer failed: %w", err)
    }

    // 🔑 8. 发送请求到 Golang 云存储服务
    req, err := http.NewRequest("POST", "http://127.0.0.1:8090/api/files/upload", body)
    if err != nil {
        return nil, fmt.Errorf("create request failed: %w", err)
    }
    req.Header.Set("Content-Type", writer.FormDataContentType())
    req.Header.Set("User-Agent", "Your-App/1.0")
    req.Header.Set("Accept", "application/json")
    
    // 设置请求超时 (30秒)
    client := &http.Client{Timeout: 30 * time.Second}
    resp, err := client.Do(req)
    if err != nil {
        return nil, fmt.Errorf("request failed: %w", err)
    }
    defer resp.Body.Close()

    // 🔑 9. 处理响应
    if resp.StatusCode >= 400 {
        respBody, _ := io.ReadAll(resp.Body)
        return nil, fmt.Errorf("cloud service error %d: %s", resp.StatusCode, string(respBody))
    }

    // 解析响应
    var result UploadResult
    if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
        return nil, fmt.Errorf("parse response failed: %w", err)
    }

    return &result, nil
}

func main() {
    // 构造 DTO
    dto := HandleUploadBase64Dto{
        ImageBase64: "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAUAAAAFCAYAAACNbyblAAAAHElEQVQI12P4//8/w38GIAXDIBKE0DHxgljNBAAO9TXL0Y4OHwAAAABJRU5ErkJggg==",
        FileType:    "image/png",
        Filename:    "test.png",
    }

    // 处理上传
    result, err := HandleUploadBase64(dto)
    if err != nil {
        logger.Error("Upload failed: %v", err)
        return
    }

    if result.Code != 200 {
        logger.Error("Cloud service error: %s", result.Message)
    } else {
        logger.Info("Upload successful! URL: %s", result.Data)
    }
}

```