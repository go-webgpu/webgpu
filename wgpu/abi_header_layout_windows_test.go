package wgpu

func platformHeaderLayoutCases() []headerLayoutCase {
	return []headerLayoutCase{
		{header: "WGPUSurfaceSourceWindowsHWND", goType: surfaceSourceWindowsHWND{}},
		{header: "WGPUSurfaceSourceSwapChainPanel", goType: surfaceSourceSwapChainPanel{}},
	}
}
