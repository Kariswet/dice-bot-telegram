# Repository Guidelines

## Project Structure & Module Organization

This is a Go Telegram dice bot. `main.go` starts the bot, `config/` loads settings and manages MongoDB, `controller/` handles Telegram updates and commands, `service/` contains Bot API calls and account/game logic, and `model/` defines persisted account documents. Unit tests live beside implementation files. Keep Telegram transport concerns separate from game and wallet rules.

## Build, Test, and Development Commands

Use Go 1.22 or newer. Run `go mod download` to install dependencies, `go test ./...` to run unit tests, and `go run .` to start long polling locally. Starting the bot requires `TELEGRAM_BOT_TOKEN`, `MONGODB_SRV`, and `MONGODB_NAME` in the environment or `.env`; tests do not require Telegram or MongoDB credentials.

## Coding Style & Naming Conventions

Follow the formatter and linter configured by the project’s manifest; run them before submitting changes. Use the language’s standard indentation and naming conventions consistently, choose descriptive names for game rules and Telegram handlers, and keep functions focused. Avoid embedding bot tokens or chat-specific values in source code.

## Testing Guidelines

Use Go's standard `testing` package. Keep test files named `*_test.go`, and cover command parsing for dice, loans, and pets; win thresholds and production cycles; Telegram API request parameters (including user mentions); and error handling without requiring Telegram credentials or a live network connection. Run `go test ./...` after changes.

## Commit & Pull Request Guidelines

No Git history is available in this checkout to establish a commit convention. Use concise imperative commit subjects, such as `Add dice result validation`. Pull requests should explain the behavior changed, note relevant testing, link related issues when available, and include screenshots only for user-visible interface changes.

## Security & Configuration

Store credentials and environment-specific settings in an untracked `.env` file or the deployment platform’s secret store. Keep a sanitized `.env.example` with required variable names, never commit real tokens, and validate required settings at startup.


## Structure Repository

```code
source/
    service  | to put all logic 
    controller | to put http request, swagger documentation, route mapping
    model | to put database representation
    dto | to put http param, similar to model but some field not included
    config | to put any configuration, database, message broker 
    util | to put helper function for repository need
    main.go | call the controller here
```

## Example 

every time you make service, do the pattern like this
```
type NAMEService struct {
    NAMEcollection *mongo.Collection | any database base on requirement
}

func NewNAMEService() *NAMEService {
    instance := config.instance() | call instace from config

    return &NAMEService{
        NAMEcollection: instance.GetCollection(dbname, collection) | adjust by database
    }
}

func (n *NAMEService) Create() (model.Response, err) {}
```

every time you make controller, do the pattern like this
```
type NAMEController struct {
    service *service.NAMEService | call the service
    router *gin.RouterGroup | use gin
}

func NewNAMEController(router *gin.RouterGroup) *NAMEController {
    c := &NAMEController{
        service: service.NewNAMEService(),
        router: router
    }

    any := c.router.Group("/any")
    any.POST("/create", c.Create)

    return c
}

// @Tags user
// @Accept json
// @Param parameter body dto.NAMERequest true "param"
// @Produce json
// @Success 201 {object} object{meta_data=model.MetadataResponse} "OK"
// @Router /v1/any/create [post]
func(c *NAMEController) Create(ctx *gin.Context) {
    startTime := time.Now()
    var resp model.Response

	var param dto.OrderCreateRequest
	if err := ctx.BindJSON(&param); err != nil {
		log.Println(err)
		resp.Metadata.Message = "invalid json or validation"
		util.SetMetadataResponse(ctx, http.StatusBadRequest, startTime, &resp)
		return
	}

    resp = o.service.Create(param)
	statusCode := http.StatusCreated

	switch {
	case resp.Metadata.Message == "duplicate sku in request":
		statusCode = http.StatusBadRequest
	case resp.Metadata.Message == "insufficient stock":
		statusCode = http.StatusConflict
	case resp.Metadata.Message != "OK":
		statusCode = http.StatusInternalServerError
	}

	util.SetMetadataResponse(ctx, statusCode, startTime, &resp)
}
```

standarization for response mapping
```
package model

type MetadataResponse struct {
	Status        bool   `json:"status"`
	Message       string `json:"message"`
	TimeExecution string `json:"time_execution"`
}

type Response struct {
	Metadata MetadataResponse `json:"metadata"`
	Data     interface{}      `json:"data"`
}

type PaginatedResponse struct {
	Data  interface{} `json:"data"`
	Page  int         `json:"page"`
	Limit int         `json:"limit"`
	Total int64       `json:"total"`
}

```

every time you make config, do the pattern like this
```
type MongoManager struct {
	client *mongo.Client
}

var (
	mongoInstance *MongoManager
	mongoOnce     sync.Once
)

func GetMongoInstance() *MongoManager {
	mongoOnce.Do(func() {
		mongoInstance = &MongoManager{}
		mongoInstance.initMongoConnection()
	})
	return mongoInstance
}

func (m *MongoManager) initMongoConnection() {
	srv := os.Getenv("MONGODB_SRV")
	if srv == "" {
		log.Println("MongoDB: missing environtment MONGODB_SRV")
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(srv))
	if err != nil {
		log.Printf("MongoDB: connection failed: %v", err)
		return
	}

	if err := client.Ping(ctx, nil); err != nil {
		log.Printf("MongoDB ping failed: %v", err)
		return
	}

	m.client = client
	log.Println("MongoDB connected")
}

func (m *MongoManager) GetCollection(dbName, collectionName string) *mongo.Collection {
	return m.client.Database(dbName).Collection(collectionName)
}

func (m *MongoManager) Close() error {
	if m.client != nil {
		return m.client.Disconnect(context.Background())
	}
	return nil
}

```

## Library

gin
mongo use v1 not v2
swagger

## Test

create unit test and run for every task done. check if have any error 

## Documentatio

user swagger, github.com/swaggo/gin-swagger, github.com/swaggo/files , github.com/swaggo/gin-swagger 

## Main file
for example, the main file will have look like this
```
package main

import (
	"log"
	"time"

	"stockflow/controller"
	"stockflow/docs"

	"github.com/gin-contrib/cors"
	"github.com/gin-contrib/gzip"
	"github.com/gin-gonic/gin"

	_ "github.com/joho/godotenv/autoload"

	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// @title           stockflow
// @version         1.0
// @description     stockflow documentation
func main() {
	log.SetFlags(log.LstdFlags | log.Llongfile)

	router := gin.Default()
	router.Use(gzip.Gzip(gzip.BestSpeed))

	router.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:5173"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	basePath := "/api/"
	docs.SwaggerInfo.BasePath = basePath
	router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	router.StaticFile("/rapidoc.html", "docs/rapidoc.html")

	api := router.Group(basePath)
	api.GET("/ping", func(ctx *gin.Context) { ctx.JSON(200, gin.H{"message": "hello"}) })

	// service.NewStockService()
	controller.NewProductController(api)
	controller.NewOrderController(api)

	router.Run(":8000")
}

```
