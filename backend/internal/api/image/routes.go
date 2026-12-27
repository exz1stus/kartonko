package image

import "github.com/gin-gonic/gin"

func (h *Handler) RegisterRoutes(public *gin.RouterGroup, protected *gin.RouterGroup) {
	public.GET("", h.GetImagesByQuery)

	public.GET("/events", h.StreamImageChanges)
	public.GET("/:id", h.GetImage)
	public.GET("/name/:name", h.GetImageByName)
	public.GET("/hash/:hash", h.GetImageByHash)

	public.GET("/:id/raw", h.GetRawImage)
	public.GET("/name/:name/raw", h.GetRawImageByName)
	public.GET("/hash/:hash/raw", h.GetRawImageByHash)

	public.GET("/:id/thumb", h.GetRawThumbnail)
	public.GET("/name/:name/thumb", h.GetRawThumbnailByName)
	public.GET("/hash/:hash/thumb", h.GetRawThumbnailByHash)

	public.POST("/similar", h.PostSimilarImage)
	public.GET("/:id/similar", h.GetSimilarImage)

	protected.GET("/:id/processing", h.GetImageProcessing)
	protected.PATCH("/:id", h.PatchImage)
	protected.PUT("/:id/file", h.PutImageFile)

	protected.POST("", h.PostImage)
	protected.POST("/batch", h.PostImagesBatch)
	protected.POST("/duplicates", h.PostImageDuplicates)

	protected.DELETE("", h.DeleteImagesByQuery)
	protected.DELETE("/:id", h.DeleteImage)
	protected.DELETE("/name/:name", h.DeleteImageByName)
}
